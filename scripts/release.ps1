param(
    [string]$Version,
    [ValidateSet("", "patch", "minor", "major")]
    [string]$Bump = "",
    [switch]$Yes,
    [switch]$DryRun,
    [switch]$Direct,
    [switch]$Force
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

function ConvertFrom-SemVer {
    param(
        [Parameter(Mandatory)]
        [string]$Raw,
        [switch]$RequireVPrefix
    )

    $pattern = if ($RequireVPrefix) {
        '^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([0-9A-Za-z.-]+))?$'
    } else {
        '^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([0-9A-Za-z.-]+))?$'
    }

    if ($Raw -notmatch $pattern) {
        return $null
    }

    $major = [int64]$Matches[1]
    $minor = [int64]$Matches[2]
    $patch = [int64]$Matches[3]
    $pre   = if ($Matches[4]) { $Matches[4] } else { "" }

    if ($pre) {
        foreach ($part in ($pre -split '\.')) {
            if ([string]::IsNullOrEmpty($part)) { return $null }
            if ($part -match '^0\d+$') { return $null }
        }
    }

    $ver = if ($pre) { "$major.$minor.$patch-$pre" } else { "$major.$minor.$patch" }
    return [PSCustomObject]@{
        Major      = $major
        Minor      = $minor
        Patch      = $patch
        Prerelease = $pre
        Version    = $ver
        Tag        = "v$ver"
    }
}

function Compare-SemVer {
    param($A, $B)

    foreach ($field in @("Major", "Minor", "Patch")) {
        if ($A.$field -lt $B.$field) { return -1 }
        if ($A.$field -gt $B.$field) { return 1 }
    }

    $aPre = $A.Prerelease
    $bPre = $B.Prerelease
    if (-not $aPre -and -not $bPre) { return 0 }
    if ($aPre -and -not $bPre) { return -1 }
    if (-not $aPre -and $bPre) { return 1 }

    $aParts = $aPre -split '\.'
    $bParts = $bPre -split '\.'
    $len = [Math]::Min($aParts.Count, $bParts.Count)

    for ($i = 0; $i -lt $len; $i++) {
        $ap = $aParts[$i]
        $bp = $bParts[$i]
        if ($ap -ceq $bp) { continue }

        $aNum = $ap -match '^\d+$'
        $bNum = $bp -match '^\d+$'

        if ($aNum -and $bNum) {
            $ai = [int64]$ap
            $bi = [int64]$bp
            if ($ai -lt $bi) { return -1 }
            if ($ai -gt $bi) { return 1 }
        } elseif ($aNum) {
            return -1
        } elseif ($bNum) {
            return 1
        } else {
            $ord = [string]::CompareOrdinal($ap, $bp)
            if ($ord -lt 0) { return -1 }
            if ($ord -gt 0) { return 1 }
        }
    }

    if ($aParts.Count -lt $bParts.Count) { return -1 }
    if ($aParts.Count -gt $bParts.Count) { return 1 }
    return 0
}

# 1. Argument & environment pre-flight checks
if ($Version -and $Bump) {
    Write-Error "Pass either VERSION or BUMP, not both."
    exit 1
}

if (-not $Direct -and -not $DryRun -and -not (Get-Command gh -ErrorAction SilentlyContinue)) {
    Write-Error "GitHub CLI (gh) is not installed or not in PATH. Install gh or pass DIRECT=true."
    exit 1
}

$currentBranch = (git rev-parse --abbrev-ref HEAD).Trim()
if ($currentBranch -ne "main") {
    Write-Error "Current branch is '$currentBranch'. Switch to 'main' before releasing."
    exit 1
}

$dirty = git status --porcelain
if ($dirty) {
    Write-Error "Working tree is dirty. Commit or stash changes before running task release."
    exit 1
}

if (Test-Path "go.sum") {
    Write-Error "go.sum exists in repository root. Remove it to preserve the zero-dependency policy."
    exit 1
}

Invoke-Native git @("fetch", "origin", "main", "--tags", "--quiet")

$behindCount = [int](git rev-list --count "HEAD..origin/main").Trim()
if ($behindCount -gt 0) {
    Write-Error "Local 'main' is $behindCount commit(s) behind 'origin/main'. Run 'git pull --ff-only origin main' first."
    exit 1
}

$aheadCount = [int](git rev-list --count "origin/main..HEAD").Trim()
if ($aheadCount -gt 0) {
    Write-Error "Local 'main' has $aheadCount unpushed commit(s). Push or open a PR before releasing."
    exit 1
}

# 2. Read current version from core_config.go and latest SemVer tag
$configPath = (Resolve-Path "core_config.go").Path
$configRaw  = [System.IO.File]::ReadAllText($configPath)
$verMatch   = [regex]::Match($configRaw, '(?m)^const Version = "([^"]+)"\r?$')
if (-not $verMatch.Success) {
    Write-Error "Could not find 'const Version = ""...""' in core_config.go."
    exit 1
}

$configVer = ConvertFrom-SemVer -Raw $verMatch.Groups[1].Value
if (-not $configVer) {
    Write-Error "core_config.go Version '$($verMatch.Groups[1].Value)' is not valid SemVer."
    exit 1
}

$allTags = @(git tag --list 'v*' | Where-Object { $_ })
$latestTag = $null
foreach ($t in $allTags) {
    $parsed = ConvertFrom-SemVer -Raw $t.Trim() -RequireVPrefix
    if ($parsed) {
        if (-not $latestTag -or (Compare-SemVer $parsed $latestTag) -gt 0) {
            $latestTag = $parsed
        }
    }
}

# 3. Resolve target version
$target = $null
if ($Version) {
    $target = ConvertFrom-SemVer -Raw $Version.Trim() -RequireVPrefix
    if (-not $target) {
        Write-Error "Invalid VERSION '$Version'. Use SemVer with a leading 'v' (for example, v0.1.2 or v0.2.0-rc.1)."
        exit 1
    }
} else {
    $effectiveBump = if ($Bump) { $Bump } else { "patch" }

    if (-not $latestTag) {
        if ($Bump) {
            $baseVer = $configVer
        } else {
            # Untagged repository: release the version currently set in core_config.go
            $target = $configVer
        }
    } elseif (-not $Bump -and (Compare-SemVer $configVer $latestTag) -gt 0) {
        # core_config.go was already bumped ahead of the latest tag
        $target = $configVer
    } else {
        $baseVer = $latestTag
        if ((Compare-SemVer $configVer $baseVer) -gt 0) {
            $baseVer = $configVer
        }
    }

    if (-not $target) {
        switch ($effectiveBump) {
            "patch" {
                if ($baseVer.Prerelease) {
                    $nextStr = "v$($baseVer.Major).$($baseVer.Minor).$($baseVer.Patch)"
                } else {
                    $nextStr = "v$($baseVer.Major).$($baseVer.Minor).$($baseVer.Patch + 1)"
                }
            }
            "minor" {
                $nextStr = "v$($baseVer.Major).$($baseVer.Minor + 1).0"
            }
            "major" {
                $nextStr = "v$($baseVer.Major + 1).0.0"
            }
        }
        $target = ConvertFrom-SemVer -Raw $nextStr -RequireVPrefix
    }
}

# 4. Monotonic SemVer guards (block lower or already-published versions)
if ($latestTag) {
    $cmpTag = Compare-SemVer $target $latestTag
    if ($cmpTag -lt 0) {
        Write-Error "Blocked downgrade: target $($target.Tag) is lower than latest published tag $($latestTag.Tag)."
        exit 1
    }
    if ($cmpTag -eq 0) {
        Write-Error "Blocked duplicate release: target $($target.Tag) equals latest published tag $($latestTag.Tag). Go module tags are immutable."
        exit 1
    }
}

if ((Compare-SemVer $target $configVer) -lt 0) {
    Write-Error "Blocked downgrade: target $($target.Tag) is lower than core_config.go Version $($configVer.Tag)."
    exit 1
}

& git show-ref --verify --quiet "refs/tags/$($target.Tag)"
if ($LASTEXITCODE -eq 0) {
    Write-Error "Tag $($target.Tag) already exists locally."
    exit 1
}

$remoteTag = git ls-remote --tags origin "refs/tags/$($target.Tag)"
if ($remoteTag) {
    Write-Error "Tag $($target.Tag) already exists on origin."
    exit 1
}

# 5. Go Semantic Import Versioning guard (go.mod /v2+ requirement)
$goModRaw = [System.IO.File]::ReadAllText((Resolve-Path "go.mod").Path)
$modMatch = [regex]::Match($goModRaw, '(?m)^module\s+(\S+)\s*$')
if (-not $modMatch.Success) {
    Write-Error "Could not parse module path from go.mod."
    exit 1
}
$modulePath = $modMatch.Groups[1].Value

if ($target.Major -ge 2) {
    $requiredSuffix = "/v$($target.Major)"
    if (-not $modulePath.EndsWith($requiredSuffix)) {
        Write-Error "Blocked $($target.Tag): Go modules v2+ require module path ending in '$requiredSuffix' in go.mod (current: '$modulePath'). Update go.mod and import paths first."
        exit 1
    }
} else {
    if ($modulePath -match '/v([2-9]|[1-9]\d+)$') {
        Write-Error "Blocked $($target.Tag): go.mod declares major version suffix '$modulePath', which is incompatible with $($target.Tag)."
        exit 1
    }
}

# 6. Empty-release guard
$commitsSinceLast = @()
if ($latestTag) {
    $commitsSinceLast = @(git log --oneline "$($latestTag.Tag)..HEAD" | Where-Object { $_ })
    if ($commitsSinceLast.Count -eq 0 -and -not $Force) {
        Write-Error "No new commits on main since $($latestTag.Tag). Pass FORCE=true to cut an empty release anyway."
        exit 1
    }
} else {
    $commitsSinceLast = @(git log --oneline -n 10 | Where-Object { $_ })
}

$needsConfigUpdate = ($configVer.Version -cne $target.Version)
$changelogNote = ""
if (Test-Path "CHANGELOG.md") {
    $changelogRaw = [System.IO.File]::ReadAllText((Resolve-Path "CHANGELOG.md").Path)
    if ($changelogRaw -notmatch "(?m)^## \[$([regex]::Escape($target.Tag))\]") {
        $changelogNote = "Note: CHANGELOG.md does not have a '## [$($target.Tag)]' heading yet."
    }
}

# 7. Preview & confirm
Write-Host ""
Write-Host "Latest tag:     $(if ($latestTag) { $latestTag.Tag } else { '(none)' })" -ForegroundColor DarkGray
Write-Host "core_config.go: $($configVer.Version) -> $($target.Version)$(if (-not $needsConfigUpdate) { ' (unchanged)' })" -ForegroundColor Cyan
Write-Host "Target tag:     $($target.Tag)" -ForegroundColor Green
Write-Host "Mode:           $(if (-not $needsConfigUpdate) { 'Tag main directly' } elseif ($Direct) { 'Direct commit to main + tag' } else { 'Release PR -> CI -> squash-merge -> tag' })" -ForegroundColor Yellow
if ($commitsSinceLast.Count -gt 0) {
    Write-Host "`nCommits included ($($commitsSinceLast.Count)):" -ForegroundColor DarkGray
    $commitsSinceLast | Select-Object -First 15 | ForEach-Object { Write-Host "  $_" }
    if ($commitsSinceLast.Count -gt 15) {
        Write-Host "  ...and $($commitsSinceLast.Count - 15) more" -ForegroundColor DarkGray
    }
}
if ($changelogNote) {
    Write-Host "`n$changelogNote" -ForegroundColor Yellow
}
Write-Host ""

if ($DryRun) {
    Write-Host "Dry run complete. No files, commits, or tags were created." -ForegroundColor Cyan
    exit 0
}

if (-not $Yes) {
    $ans = Read-Host "Press Enter to release $($target.Tag) (or type 'n' to cancel)"
    if ($ans -match '^[nN]') {
        Write-Host "Release cancelled." -ForegroundColor Yellow
        exit 0
    }
}

# 8. Update core_config.go (if needed) and run full local CI suite
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
$didModifyConfig = $false

try {
    if ($needsConfigUpdate) {
        $rx = [regex]'(?m)^(const Version = )"[^"]+"'
        $updatedConfig = $rx.Replace($configRaw, "`${1}""$($target.Version)""", 1)
        if ($updatedConfig -ceq $configRaw) {
            throw "Failed to update const Version in core_config.go."
        }
        [System.IO.File]::WriteAllText($configPath, $updatedConfig, $utf8NoBom)
        $didModifyConfig = $true
    }

    Write-Host "Running local verification (fmt, tidy, vet, staticcheck, test -race)..." -ForegroundColor Cyan
    $unfmt = @(gofmt -l . | Where-Object { $_ })
    if ($unfmt.Count -gt 0) {
        throw "Unformatted Go files found:`n$($unfmt -join "`n")"
    }

    Invoke-Native go @("mod", "tidy")
    if (Test-Path "go.sum") {
        throw "go.sum was created by go mod tidy. This SDK must remain zero-dependency."
    }

    Invoke-Native go @("vet", "./...")
    Invoke-Native go @("run", "honnef.co/go/tools/cmd/staticcheck@latest", "./...")
    Invoke-Native go @("test", "-race", "-count=1", "./...")
}
catch {
    if ($didModifyConfig) {
        & git checkout -- core_config.go | Out-Null
        Write-Host "Reverted core_config.go after local verification failure." -ForegroundColor Yellow
    }
    Write-Error $_
    exit 1
}

# 9. Commit and land version bump on main (if core_config.go changed)
$commitTitle = "chore(release): prepare $($target.Tag)"
$prBody = "Bumps ``Version`` in ``core_config.go`` from ``$($configVer.Version)`` to ``$($target.Version)`` for ``$($target.Tag)``."

if ($didModifyConfig) {
    if ($Direct) {
        Invoke-Native git @("add", "core_config.go")
        Invoke-Native git @("commit", "-m", $commitTitle)
        Invoke-Native git @("push", "origin", "main")
    } else {
        $releaseBranch = "chore/release-$($target.Tag)"
        & git show-ref --verify --quiet "refs/heads/$releaseBranch"
        if ($LASTEXITCODE -eq 0) {
            $releaseBranch = "$releaseBranch-$(Get-Date -Format 'MMdd-HHmm')"
        }

        $bodyFile = [System.IO.Path]::GetTempFileName()
        [System.IO.File]::WriteAllText($bodyFile, "$prBody`n", $utf8NoBom)

        try {
            Invoke-Native git @("checkout", "-b", $releaseBranch)
            Invoke-Native git @("add", "core_config.go")
            Invoke-Native git @("commit", "-m", $commitTitle)
            Invoke-Native git @("push", "-u", "origin", $releaseBranch)

            $prOutput = & gh pr create --base main --head $releaseBranch --title $commitTitle --body-file $bodyFile
            if ($LASTEXITCODE -ne 0) { throw "gh pr create failed." }
            $prUrl = ($prOutput | Select-Object -Last 1).Trim()
            Write-Host "Created release PR: $prUrl" -ForegroundColor Cyan

            $hasChecks = $false
            for ($i = 1; $i -le 5; $i++) {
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

            $merged = $false
            for ($attempt = 1; $attempt -le 3; $attempt++) {
                & gh pr merge $prUrl --squash --delete-branch --subject $commitTitle --body-file $bodyFile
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

            Invoke-Native git @("checkout", "main")
            Invoke-Native git @("pull", "--ff-only", "origin", "main")
            & git show-ref --verify --quiet "refs/heads/$releaseBranch"
            if ($LASTEXITCODE -eq 0) {
                & git branch -D $releaseBranch | Out-Null
            }
        }
        finally {
            Remove-Item -Force -ErrorAction SilentlyContinue $bodyFile
        }
    }
}

# 10. Final check on main, tag, and push to trigger .github/workflows/release.yml
Invoke-Native git @("pull", "--ff-only", "origin", "main")
$finalConfig = [System.IO.File]::ReadAllText($configPath)
if ($finalConfig -notmatch "(?m)^const Version = `"$([regex]::Escape($target.Version))`"\r?$") {
    Write-Error "Post-merge verification failed: core_config.go on main does not contain Version = ""$($target.Version)""."
    exit 1
}

Invoke-Native git @("tag", "-a", $target.Tag, "-m", "Release $($target.Tag)")
Invoke-Native git @("push", "origin", $target.Tag)

Write-Host "`nReleased $($target.Tag). GitHub Actions (.github/workflows/release.yml) is publishing the release." -ForegroundColor Green
Write-Host "Verify proxy indexing once the workflow completes:" -ForegroundColor DarkGray
Write-Host "  task proxy:check VERSION=$($target.Tag)" -ForegroundColor Cyan