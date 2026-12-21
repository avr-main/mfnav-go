param(
    [switch]$Yes,
    [switch]$OpenBrowser,
    [switch]$NoMerge,
    [switch]$SkipChecks,
    [string]$Base = "main",
    [string]$Model = "gemini-3.5-flash-lite"
)

$ErrorActionPreference = "Stop"

function Invoke-Native {
    param(
        [string]$File,
        [string[]]$ArgsList
    )
    & $File @ArgsList
    if ($LASTEXITCODE -ne 0) {
        throw "Command failed ($LASTEXITCODE): $File $($ArgsList -join ' ')"
    }
}

# 1. Pre-flight checks
if (-not $env:GEMINI_API_KEY) {
    Write-Error "GEMINI_API_KEY is not set. Add it to your User environment variables and restart PowerShell."
    exit 1
}

if (-not (Get-Command gh -ErrorAction SilentlyContinue)) {
    Write-Error "GitHub CLI (gh) is not installed or not in PATH. Install with: winget install --id GitHub.cli"
    exit 1
}

$currentBranch = (git rev-parse --abbrev-ref HEAD).Trim()
if ($currentBranch -ne $Base) {
    Write-Error "Current branch is '$currentBranch'. Switch to '$Base' or pass BASE=$currentBranch."
    exit 1
}

& git fetch origin $Base --quiet
if ($LASTEXITCODE -ne 0) {
    Write-Error "Failed to fetch 'origin/$Base'. Verify the remote branch exists."
    exit 1
}

$behindCount = [int](git rev-list --count "HEAD..origin/$Base").Trim()
if ($behindCount -gt 0) {
    Write-Error "Local '$Base' is $behindCount commit(s) behind 'origin/$Base'. Run 'git pull --ff-only origin $Base' first."
    exit 1
}

if (Test-Path "go.sum") {
    Write-Error "go.sum exists in repository root. Remove it to preserve the zero-dependency policy."
    exit 1
}

$status = git status --porcelain
if (-not $status) {
    Write-Host "No changes to commit on $Base." -ForegroundColor Yellow
    exit 0
}

# 2. Stage changes and verify no forbidden/scratch files are included
Invoke-Native git @("add", "-A")

$stagedFiles = @(git diff --cached --name-only | Where-Object { $_ })
$forbidden = @($stagedFiles | Where-Object { $_ -match '(^|/)\.env(\.|$)|^go\.sum$|\.out$' })
if ($forbidden.Count -gt 0) {
    & git reset | Out-Null
    Write-Error "Refusing to commit forbidden or scratch files: $($forbidden -join ', ')"
    exit 1
}

# 3. Run local Go verification when Go files or go.mod changed
$hasGoChanges = (@($stagedFiles | Where-Object { $_ -match '\.go$|^go\.mod$' })).Count -gt 0
if ($hasGoChanges -and -not $SkipChecks) {
    Write-Host "Running local Go checks (gofmt, go vet, go test -race)..." -ForegroundColor Cyan
    $unfmt = @(gofmt -l . | Where-Object { $_ })
    if ($unfmt.Count -gt 0) {
        & git reset | Out-Null
        Write-Error "Unformatted Go files found. Run 'task fmt' first:`n$($unfmt -join "`n")"
        exit 1
    }

    & go vet ./...
    if ($LASTEXITCODE -ne 0) {
        & git reset | Out-Null
        Write-Error "go vet failed. Fix issues before committing."
        exit 1
    }

    & go test -race -count=1 ./...
    if ($LASTEXITCODE -ne 0) {
        & git reset | Out-Null
        Write-Error "go test -race failed. Fix failing tests before committing."
        exit 1
    }
}

# 4. Build compact diff context
$stat = (git diff --cached --stat | Out-String).Trim()
$diff = (git diff --cached -- . ":(exclude)*lock*" ":(exclude)go.sum" ":(exclude)*.min.*" | Out-String)
if ([string]::IsNullOrWhiteSpace($diff)) {
    $diff = "(Only lockfiles or binary files changed.)"
} elseif ($diff.Length -gt 24000) {
    $diff = $diff.Substring(0, 24000) + "`n...[diff truncated for brevity]"
}

# 5. Ask Gemini REST API for structured branch name, title, and PR body
$systemPrompt = @"
You write Git metadata for github.com/avr-main/mfnav-go, an idiomatic zero-dependency Go SDK.
Return valid JSON matching the requested schema with deterministic, concise technical prose:
- Use active voice and imperative mood.
- Approved Conventional Commit types: feat, fix, docs, refactor, perf, test, build, ci, chore, revert.
- Never end the title with a period.
- Never include usernames, emails, or commit hashes.
"@

$userPrompt = @"
Analyze this git diff and return JSON with three fields:
- branch: short lowercase kebab-case branch name prefixed with feat/, fix/, docs/, refactor/, perf/, test/, build/, ci/, or chore/ (max 40 chars, for example feat/funds-plan-filter)
- title: Conventional Commit title (max 72 chars, imperative mood, no trailing period, for example feat(funds): add ByPlan and Option filters)
- body: concise Markdown bullet list (2-5 bullets starting with '- ') summarizing the key changes.

FILE SUMMARY:
$stat

DIFF:
$diff
"@

$payload = @{
    systemInstruction = @{
        parts = @(@{ text = $systemPrompt })
    }
    contents = @(@{
        role  = "user"
        parts = @(@{ text = $userPrompt })
    })
    generationConfig = @{
        responseMimeType = "application/json"
        responseSchema   = @{
            type       = "OBJECT"
            properties = @{
                branch = @{ type = "STRING" }
                title  = @{ type = "STRING" }
                body   = @{ type = "STRING" }
            }
            required = @("branch", "title", "body")
        }
    }
} | ConvertTo-Json -Depth 10

$bodyBytes = [System.Text.Encoding]::UTF8.GetBytes($payload)
$headers = @{ "x-goog-api-key" = $env:GEMINI_API_KEY }
$modelsToTry = @($Model, "gemini-3.1-flash-lite") | Select-Object -Unique
$res = $null

Write-Host "Generating branch name, title, and PR description..." -ForegroundColor Cyan
foreach ($m in $modelsToTry) {
    $uri = "https://generativelanguage.googleapis.com/v1beta/models/${m}:generateContent"
    try {
        $res = Invoke-RestMethod -Uri $uri -Method Post -Headers $headers -ContentType "application/json; charset=utf-8" -Body $bodyBytes
        break
    } catch {
        $statusCode = $null
        try {
            if ($_.Exception.Response -and $_.Exception.Response.StatusCode) {
                $statusCode = [int]$_.Exception.Response.StatusCode
            }
        } catch {}

        if ($statusCode -eq 429 -and $m -ne $modelsToTry[-1]) {
            Write-Host "Rate limit (429) on $m, falling back to next model..." -ForegroundColor Yellow
            continue
        }
        & git reset | Out-Null
        throw
    }
}

$textPart = $res.candidates[0].content.parts |
    Where-Object { -not $_.thought -and $_.text } |
    Select-Object -First 1

if (-not $textPart) {
    & git reset | Out-Null
    throw "Gemini response contained no JSON text output."
}

$meta = $textPart.text | ConvertFrom-Json

# Sanitize branch name and guarantee uniqueness
$branch = ($meta.branch.Trim().ToLower() -replace '[^a-z0-9/_-]', '-' -replace '-+', '-').Trim('-/')
if ($branch.Length -gt 48) {
    $branch = $branch.Substring(0, 48).TrimEnd('-/')
}
if (-not $branch -or $branch -eq $Base -or $branch -eq "main") {
    $branch = "chore/update-$(Get-Date -Format 'MMdd-HHmm')"
}
& git show-ref --verify --quiet "refs/heads/$branch"
if ($LASTEXITCODE -eq 0) {
    $branch = "$branch-$(Get-Date -Format 'MMdd-HHmm')"
}

$title = $meta.title.Trim().TrimEnd('.')
$body  = $meta.body.Trim()

# 6. Preview & confirm (skipped with: task commit YES=true)
Write-Host ""
Write-Host "Base:   $Base" -ForegroundColor DarkGray
Write-Host "Files:" -ForegroundColor DarkGray
Write-Host $stat
Write-Host ""
Write-Host "Branch: $branch" -ForegroundColor Green
Write-Host "Title:  $title" -ForegroundColor Yellow
Write-Host "Body:`n$body" -ForegroundColor White
Write-Host ""

if (-not $Yes) {
    $actionText = if ($NoMerge) { "branch, commit, push, and open PR" } else { "branch, PR, wait for CI, merge, and sync $Base" }
    $ans = Read-Host "Press Enter to $actionText (or type 'n' to cancel)"
    if ($ans -match '^[nN]') {
        & git reset | Out-Null
        Write-Host "Cancelled. Changes unstaged and left safely on $Base." -ForegroundColor Yellow
        exit 0
    }
}

# Write UTF-8 (no BOM) temp files to avoid PowerShell multiline quoting issues
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
$msgFile  = [System.IO.Path]::GetTempFileName()
$bodyFile = [System.IO.Path]::GetTempFileName()
[System.IO.File]::WriteAllText($msgFile, "$title`n`n$body`n", $utf8NoBom)
[System.IO.File]::WriteAllText($bodyFile, "$body`n", $utf8NoBom)

try {
    # Create branch and carry staged changes off base
    Invoke-Native git @("checkout", "-b", $branch)

    # Commit and push branch
    Invoke-Native git @("commit", "-F", $msgFile)
    Invoke-Native git @("push", "-u", "origin", $branch)

    # Create PR
    $prOutput = & gh pr create --base $Base --head $branch --title $title --body-file $bodyFile
    if ($LASTEXITCODE -ne 0) { throw "gh pr create failed." }
    $prUrl = ($prOutput | Select-Object -Last 1).Trim()
    Write-Host "Created PR: $prUrl" -ForegroundColor Cyan

    if ($OpenBrowser) {
        Start-Process $prUrl
    }

    if ($NoMerge) {
        Write-Host "`nPR opened without merging (-NoMerge). Current branch: $branch" -ForegroundColor Green
        exit 0
    }

    # Wait for CI checks when non-Markdown files changed (test.yml ignores **/*.md)
    $expectsCI = (@($stagedFiles | Where-Object { $_ -notmatch '\.md$' })).Count -gt 0
    $hasChecks = $false
    $pollAttempts = if ($expectsCI) { 5 } else { 1 }
    for ($i = 1; $i -le $pollAttempts; $i++) {
        Start-Sleep -Seconds 3
        $checksJson = & gh pr view $prUrl --json statusCheckRollup 2>$null
        if ($LASTEXITCODE -eq 0 -and $checksJson) {
            $rollup = ($checksJson | ConvertFrom-Json).statusCheckRollup
            if ($rollup -and $rollup.Count -gt 0) {
                $hasChecks = $true
                break
            }
        }
    }

    if ($hasChecks) {
        Write-Host "Waiting for GitHub Actions checks to pass..." -ForegroundColor Cyan
        Invoke-Native gh @("pr", "checks", $prUrl, "--watch", "--interval", "5")
    }

    # Squash-merge PR with brief retry for GitHub mergeability calculation
    $merged = $false
    for ($attempt = 1; $attempt -le 3; $attempt++) {
        & gh pr merge $prUrl --squash --delete-branch --subject $title --body-file $bodyFile
        if ($LASTEXITCODE -eq 0) {
            $merged = $true
            break
        }
        Write-Host "Waiting for GitHub to finalize PR mergeability (attempt $attempt/3)..." -ForegroundColor Yellow
        Start-Sleep -Seconds 2
    }
    if (-not $merged) {
        throw "gh pr merge failed after 3 attempts. PR is open at: $prUrl"
    }

    # Sync merged commit back to local base and remove temporary local branch
    Invoke-Native git @("checkout", $Base)
    Invoke-Native git @("pull", "--ff-only", "origin", $Base)
    & git show-ref --verify --quiet "refs/heads/$branch"
    if ($LASTEXITCODE -eq 0) {
        & git branch -D $branch | Out-Null
    }

    Write-Host "`nMerged and synced to $Base. Ready to keep coding." -ForegroundColor Green
}
catch {
    Write-Error $_
    Write-Host "Nothing was lost - your edits are intact on your current branch. Run 'git status' to inspect." -ForegroundColor Yellow
    exit 1
}
finally {
    Remove-Item -Force -ErrorAction SilentlyContinue $msgFile, $bodyFile
}