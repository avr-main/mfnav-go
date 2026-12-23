package mfnav

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	t.Parallel()

	got := DefaultConfig()
	if got.BaseURL != DefaultBaseURL {
		t.Errorf("DefaultConfig().BaseURL = %q, want %q", got.BaseURL, DefaultBaseURL)
	}
	if got.HTTPClient != nil {
		t.Errorf("DefaultConfig().HTTPClient = %v, want nil", got.HTTPClient)
	}
	if got.Timeout != defaultTimeout {
		t.Errorf("DefaultConfig().Timeout = %s, want %s", got.Timeout, defaultTimeout)
	}
	if got.UserAgent != defaultUserAgent {
		t.Errorf("DefaultConfig().UserAgent = %q, want %q", got.UserAgent, defaultUserAgent)
	}
	if got.Retries != defaultRetries {
		t.Errorf("DefaultConfig().Retries = %d, want %d", got.Retries, defaultRetries)
	}
	if got.BackoffInitial != defaultBackoffInitial {
		t.Errorf("DefaultConfig().BackoffInitial = %s, want %s", got.BackoffInitial, defaultBackoffInitial)
	}
	if got.BackoffMax != defaultBackoffMax {
		t.Errorf("DefaultConfig().BackoffMax = %s, want %s", got.BackoffMax, defaultBackoffMax)
	}
	if got.ResponseSizeMB != defaultResponseSizeMB {
		t.Errorf("DefaultConfig().ResponseSizeMB = %d, want %d", got.ResponseSizeMB, defaultResponseSizeMB)
	}
}

func TestClientConfig_ResponseBytes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mb   int
		want int64
	}{
		{name: "negative", mb: -5, want: 0},
		{name: "zero", mb: 0, want: 0},
		{name: "one_mib", mb: 1, want: bytesPerMiB},
		{name: "ten_mib", mb: 10, want: 10 * bytesPerMiB},
		{name: "max_option_mib", mb: maxResponseSizeMB, want: int64(maxResponseSizeMB) * bytesPerMiB},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := ClientConfig{ResponseSizeMB: tc.mb}
			if got := cfg.responseBytes(); got != tc.want {
				t.Errorf("ClientConfig{ResponseSizeMB: %d}.responseBytes() = %d, want %d", tc.mb, got, tc.want)
			}
		})
	}

	t.Run("overflow_caps_at_max_int64_minus_one", func(t *testing.T) {
		t.Parallel()
		const maxSafe = (math.MaxInt64 - 1) / bytesPerMiB
		if uint64(math.MaxInt) <= uint64(maxSafe) {
			t.Skip("32-bit int cannot exceed maxSafeResponseSizeMB")
		}
		cfg := ClientConfig{ResponseSizeMB: math.MaxInt}
		if got := cfg.responseBytes(); got != math.MaxInt64-1 {
			t.Errorf("ClientConfig{ResponseSizeMB: MaxInt}.responseBytes() = %d, want %d", got, int64(math.MaxInt64-1))
		}
	})
}

func TestNewClient_Defaults(t *testing.T) {
	t.Parallel()

	c, err := NewClient(nil)
	if err != nil {
		t.Fatalf("NewClient(nil) unexpected error: %v", err)
	}
	if c.baseURL != DefaultBaseURL {
		t.Errorf("Client.baseURL = %q, want %q", c.baseURL, DefaultBaseURL)
	}
	if c.httpClient == nil {
		t.Fatal("Client.httpClient = nil, want non-nil")
	}
	if c.httpClient.Timeout != defaultTimeout {
		t.Errorf("Client.httpClient.Timeout = %s, want %s", c.httpClient.Timeout, defaultTimeout)
	}
	if c.userAgent != defaultUserAgent {
		t.Errorf("Client.userAgent = %q, want %q", c.userAgent, defaultUserAgent)
	}
	if c.retries != defaultRetries {
		t.Errorf("Client.retries = %d, want %d", c.retries, defaultRetries)
	}
	if c.backoffInitial != defaultBackoffInitial {
		t.Errorf("Client.backoffInitial = %s, want %s", c.backoffInitial, defaultBackoffInitial)
	}
	if c.backoffMax != defaultBackoffMax {
		t.Errorf("Client.backoffMax = %s, want %s", c.backoffMax, defaultBackoffMax)
	}
	if c.maxResponseBytes != int64(defaultResponseSizeMB)*bytesPerMiB {
		t.Errorf("Client.maxResponseBytes = %d, want %d", c.maxResponseBytes, int64(defaultResponseSizeMB)*bytesPerMiB)
	}
	assertServicesWired(t, c)
}

func TestNewClient_OptionOrderAndHTTPClientCopy(t *testing.T) {
	t.Parallel()

	t.Run("last_option_wins", func(t *testing.T) {
		t.Parallel()
		c, err := NewClient(
			WithRetries(1),
			WithRetries(5),
			WithBaseURL("https://one.example.com"),
			WithBaseURL("https://two.example.com/api/"),
		)
		if err != nil {
			t.Fatalf("NewClient() unexpected error: %v", err)
		}
		if c.retries != 5 {
			t.Errorf("Client.retries = %d, want 5", c.retries)
		}
		if c.baseURL != "https://two.example.com/api" {
			t.Errorf("Client.baseURL = %q, want %q", c.baseURL, "https://two.example.com/api")
		}
	})

	t.Run("custom_http_client_without_timeout_option_preserves_instance", func(t *testing.T) {
		t.Parallel()
		custom := &http.Client{Timeout: 12 * time.Second}
		c, err := NewClient(WithHTTPClient(custom))
		if err != nil {
			t.Fatalf("NewClient() unexpected error: %v", err)
		}
		if c.httpClient != custom {
			t.Errorf("Client.httpClient pointer changed without WithTimeout")
		}
		if c.httpClient.Timeout != 12*time.Second {
			t.Errorf("Client.httpClient.Timeout = %s, want 12s", c.httpClient.Timeout)
		}
	})

	for _, tc := range []struct {
		name string
		opts func(hc *http.Client) []Option
	}{
		{
			name: "http_client_then_timeout",
			opts: func(hc *http.Client) []Option {
				return []Option{WithHTTPClient(hc), WithTimeout(2 * time.Second)}
			},
		},
		{
			name: "timeout_then_http_client",
			opts: func(hc *http.Client) []Option {
				return []Option{WithTimeout(2 * time.Second), WithHTTPClient(hc)}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tr := &http.Transport{}
			custom := &http.Client{Timeout: 12 * time.Second, Transport: tr}
			c, err := NewClient(tc.opts(custom)...)
			if err != nil {
				t.Fatalf("NewClient() unexpected error: %v", err)
			}
			if c.httpClient == custom {
				t.Fatal("Client.httpClient aliased caller *http.Client when WithTimeout was set")
			}
			if custom.Timeout != 12*time.Second {
				t.Errorf("caller custom.Timeout mutated to %s, want 12s", custom.Timeout)
			}
			if c.httpClient.Timeout != 2*time.Second {
				t.Errorf("Client.httpClient.Timeout = %s, want 2s", c.httpClient.Timeout)
			}
			if c.httpClient.Transport != tr {
				t.Errorf("Client.httpClient.Transport did not preserve caller transport")
			}
		})
	}
}

func TestWithBaseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rawURL  string
		wantURL string
		wantErr bool
	}{
		{name: "https_root", rawURL: "https://mfnav.in", wantURL: "https://mfnav.in"},
		{name: "http_with_port", rawURL: "http://127.0.0.1:8080", wantURL: "http://127.0.0.1:8080"},
		{name: "ipv6_host", rawURL: "http://[::1]:8080/", wantURL: "http://[::1]:8080"},
		{name: "trims_spaces_and_trailing_slashes", rawURL: "  https://api.example.com/prefix///  ", wantURL: "https://api.example.com/prefix"},
		{name: "empty", rawURL: "", wantErr: true},
		{name: "spaces_only", rawURL: "   ", wantErr: true},
		{name: "leading_tab", rawURL: "\thttps://api.example.com", wantErr: true},
		{name: "malformed", rawURL: "https://[::1", wantErr: true},
		{name: "unsupported_scheme", rawURL: "ftp://api.example.com", wantErr: true},
		{name: "missing_scheme", rawURL: "api.example.com", wantErr: true},
		{name: "missing_host", rawURL: "https://", wantErr: true},
		{name: "empty_hostname_with_port", rawURL: "https://:8080", wantErr: true},
		{name: "with_credentials", rawURL: "https://user:pass@api.example.com", wantErr: true},
		{name: "with_query", rawURL: "https://api.example.com?key=1", wantErr: true},
		{name: "with_empty_query", rawURL: "https://api.example.com?", wantErr: true},
		{name: "with_fragment", rawURL: "https://api.example.com#section", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := NewClient(WithBaseURL(tc.rawURL))
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidConfig) {
					t.Fatalf("WithBaseURL(%q) err = %v, want ErrInvalidConfig", tc.rawURL, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("WithBaseURL(%q) unexpected error: %v", tc.rawURL, err)
			}
			if c.baseURL != tc.wantURL {
				t.Errorf("WithBaseURL(%q) baseURL = %q, want %q", tc.rawURL, c.baseURL, tc.wantURL)
			}
		})
	}
}

func TestWithHTTPClient_Nil(t *testing.T) {
	t.Parallel()

	if _, err := NewClient(WithHTTPClient(nil)); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("WithHTTPClient(nil) err = %v, want ErrInvalidConfig", err)
	}
}

func TestWithTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		timeout time.Duration
		wantErr bool
	}{
		{name: "min_bound", timeout: minTimeout},
		{name: "max_bound", timeout: maxTimeout},
		{name: "mid_range", timeout: 10 * time.Second},
		{name: "less_than_min", timeout: minTimeout - time.Nanosecond, wantErr: true},
		{name: "zero", timeout: 0, wantErr: true},
		{name: "negative", timeout: -time.Second, wantErr: true},
		{name: "more_than_max", timeout: maxTimeout + time.Nanosecond, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := NewClient(WithTimeout(tc.timeout))
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidConfig) {
					t.Fatalf("WithTimeout(%s) err = %v, want ErrInvalidConfig", tc.timeout, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("WithTimeout(%s) unexpected error: %v", tc.timeout, err)
			}
			if c.httpClient.Timeout != tc.timeout {
				t.Errorf("WithTimeout(%s) Timeout = %s, want %s", tc.timeout, c.httpClient.Timeout, tc.timeout)
			}
		})
	}
}

func TestWithUserAgent(t *testing.T) {
	t.Parallel()

	maxLenUA := strings.Repeat("a", maxUserAgentLength)
	tooLongUA := strings.Repeat("a", maxUserAgentLength+1)

	tests := []struct {
		name    string
		ua      string
		wantUA  string
		wantErr bool
	}{
		{name: "simple", ua: "my-app/1.0", wantUA: "my-app/1.0"},
		{name: "trimmed_spaces", ua: "  my-app/1.0 (linux)  ", wantUA: "my-app/1.0 (linux)"},
		{name: "max_length", ua: maxLenUA, wantUA: maxLenUA},
		{name: "nested_comments", ua: "app/1.0 (os (linux; x64))", wantUA: "app/1.0 (os (linux; x64))"},
		{name: "escaped_paren_in_comment", ua: `app/1.0 (foo \) bar)`, wantUA: `app/1.0 (foo \) bar)`},
		{name: "escaped_backslash_in_comment", ua: `app/1.0 (foo \\)`, wantUA: `app/1.0 (foo \\)`},
		{name: "backslash_outside_comment", ua: `app\1.0\`, wantUA: `app\1.0\`},
		{name: "empty", ua: "", wantErr: true},
		{name: "spaces_only", ua: "   ", wantErr: true},
		{name: "too_long", ua: tooLongUA, wantErr: true},
		{name: "tab_char", ua: "app/1.0\tlinux", wantErr: true},
		{name: "newline_char", ua: "app/1.0\r\nX-Injected: 1", wantErr: true},
		{name: "del_char", ua: "app/1.0\x7f", wantErr: true},
		{name: "non_ascii", ua: "app/1.0 (€)", wantErr: true},
		{name: "unclosed_paren", ua: "app/1.0 (linux", wantErr: true},
		{name: "extra_close_paren", ua: "app/1.0 linux)", wantErr: true},
		{name: "reversed_parens", ua: "app/1.0 )(linux", wantErr: true},
		{name: "nested_unclosed_paren", ua: "app/1.0 ((linux)", wantErr: true},
		{name: "trailing_escape_in_comment", ua: `app/1.0 (foo\`, wantErr: true},
		{name: "escaped_close_leaves_unbalanced", ua: `app/1.0 (foo\)`, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := NewClient(WithUserAgent(tc.ua))
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidConfig) {
					t.Fatalf("WithUserAgent(%q) err = %v, want ErrInvalidConfig", tc.ua, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("WithUserAgent(%q) unexpected error: %v", tc.ua, err)
			}
			if c.userAgent != tc.wantUA {
				t.Errorf("WithUserAgent(%q) userAgent = %q, want %q", tc.ua, c.userAgent, tc.wantUA)
			}
		})
	}
}

func TestWithRetries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		retries int
		wantErr bool
	}{
		{name: "zero_disabled", retries: minRetries},
		{name: "max_bound", retries: maxRetries},
		{name: "mid_range", retries: 4},
		{name: "negative", retries: minRetries - 1, wantErr: true},
		{name: "more_than_max", retries: maxRetries + 1, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := NewClient(WithRetries(tc.retries))
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidConfig) {
					t.Fatalf("WithRetries(%d) err = %v, want ErrInvalidConfig", tc.retries, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("WithRetries(%d) unexpected error: %v", tc.retries, err)
			}
			if c.retries != tc.retries {
				t.Errorf("WithRetries(%d) retries = %d, want %d", tc.retries, c.retries, tc.retries)
			}
		})
	}
}

func TestWithBackoff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		initial  time.Duration
		maxDelay time.Duration
		wantErr  bool
	}{
		{name: "min_equal", initial: minBackoff, maxDelay: minBackoff},
		{name: "max_equal", initial: maxBackoff, maxDelay: maxBackoff},
		{name: "min_to_max", initial: minBackoff, maxDelay: maxBackoff},
		{name: "initial_less_than_min", initial: minBackoff - time.Nanosecond, maxDelay: time.Second, wantErr: true},
		{name: "initial_more_than_max", initial: maxBackoff + time.Nanosecond, maxDelay: maxBackoff, wantErr: true},
		{name: "max_less_than_min", initial: minBackoff, maxDelay: minBackoff - time.Nanosecond, wantErr: true},
		{name: "max_more_than_max", initial: minBackoff, maxDelay: maxBackoff + time.Nanosecond, wantErr: true},
		{name: "initial_greater_than_max", initial: 2 * time.Second, maxDelay: time.Second, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := NewClient(WithBackoff(tc.initial, tc.maxDelay))
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidConfig) {
					t.Fatalf("WithBackoff(%s, %s) err = %v, want ErrInvalidConfig", tc.initial, tc.maxDelay, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("WithBackoff(%s, %s) unexpected error: %v", tc.initial, tc.maxDelay, err)
			}
			if c.backoffInitial != tc.initial || c.backoffMax != tc.maxDelay {
				t.Errorf("WithBackoff(%s, %s) got (%s, %s)", tc.initial, tc.maxDelay, c.backoffInitial, c.backoffMax)
			}
		})
	}
}

func TestWithResponseSizeMB(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		mb      int
		wantErr bool
	}{
		{name: "min_bound", mb: minResponseSizeMB},
		{name: "max_bound", mb: maxResponseSizeMB},
		{name: "zero", mb: 0, wantErr: true},
		{name: "negative", mb: -1, wantErr: true},
		{name: "more_than_max", mb: maxResponseSizeMB + 1, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := NewClient(WithResponseSizeMB(tc.mb))
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidConfig) {
					t.Fatalf("WithResponseSizeMB(%d) err = %v, want ErrInvalidConfig", tc.mb, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("WithResponseSizeMB(%d) unexpected error: %v", tc.mb, err)
			}
			wantBytes := int64(tc.mb) * bytesPerMiB
			if c.maxResponseBytes != wantBytes {
				t.Errorf("WithResponseSizeMB(%d) maxResponseBytes = %d, want %d", tc.mb, c.maxResponseBytes, wantBytes)
			}
		})
	}
}

func TestNewClientWithConfig(t *testing.T) {
	t.Parallel()

	t.Run("nil_config", func(t *testing.T) {
		t.Parallel()
		c, err := NewClientWithConfig(nil)
		if !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("NewClientWithConfig(nil) err = %v, want ErrInvalidConfig", err)
		}
		if c != nil {
			t.Errorf("NewClientWithConfig(nil) client = %v, want nil", c)
		}
	})

	t.Run("copies_config_and_skips_validation", func(t *testing.T) {
		t.Parallel()
		cfg := DefaultConfig()
		cfg.BaseURL = "http://localhost:9999"
		cfg.Retries = 0
		cfg.BackoffInitial = time.Millisecond
		cfg.BackoffMax = 5 * time.Millisecond
		cfg.ResponseSizeMB = 0

		c, err := NewClientWithConfig(&cfg)
		if err != nil {
			t.Fatalf("NewClientWithConfig() unexpected error: %v", err)
		}

		// Mutating caller cfg must not affect the constructed Client.
		cfg.BaseURL = "https://mutated.example.com"
		cfg.Retries = 9

		if c.baseURL != "http://localhost:9999" {
			t.Errorf("Client.baseURL = %q, want %q", c.baseURL, "http://localhost:9999")
		}
		if c.retries != 0 {
			t.Errorf("Client.retries = %d, want 0", c.retries)
		}
		if c.maxResponseBytes != 0 {
			t.Errorf("Client.maxResponseBytes = %d, want 0 (unlimited)", c.maxResponseBytes)
		}
		assertServicesWired(t, c)
	})

	t.Run("custom_http_client_ignores_config_timeout", func(t *testing.T) {
		t.Parallel()
		custom := &http.Client{Timeout: 7 * time.Second}
		cfg := DefaultConfig()
		cfg.HTTPClient = custom
		cfg.Timeout = 99 * time.Second

		c, err := NewClientWithConfig(&cfg)
		if err != nil {
			t.Fatalf("NewClientWithConfig() unexpected error: %v", err)
		}
		if c.httpClient != custom {
			t.Errorf("Client.httpClient did not use supplied custom *http.Client")
		}
		if c.httpClient.Timeout != 7*time.Second {
			t.Errorf("Client.httpClient.Timeout = %s, want 7s", c.httpClient.Timeout)
		}
	})
}

func assertServicesWired(t *testing.T, c *Client) {
	t.Helper()

	if c.Categories == nil || c.Categories.client != c {
		t.Errorf("Client.Categories = %#v, want non-nil wired to client", c.Categories)
	}
	if c.Dates == nil || c.Dates.client != c {
		t.Errorf("Client.Dates = %#v, want non-nil wired to client", c.Dates)
	}
	if c.Funds == nil || c.Funds.client != c {
		t.Errorf("Client.Funds = %#v, want non-nil wired to client", c.Funds)
	}
	if c.NAV == nil || c.NAV.client != c {
		t.Errorf("Client.NAV = %#v, want non-nil wired to client", c.NAV)
	}
}
