package mfnav

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePageAndLimit(t *testing.T) {
	t.Parallel()

	t.Run("page", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name    string
			val     int
			wantErr bool
		}{
			{name: "min", val: minPage},
			{name: "mid", val: 42},
			{name: "max", val: maxPage},
			{name: "zero", val: 0, wantErr: true},
			{name: "negative", val: -1, wantErr: true},
			{name: "more_than_max", val: maxPage + 1, wantErr: true},
		} {
			err := validatePage(tc.val, "funds.search")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Errorf("validatePage(%d) err = %v, want ErrInvalidArgument", tc.val, err)
				}
			} else if err != nil {
				t.Errorf("validatePage(%d) unexpected error: %v", tc.val, err)
			}
		}
	})

	t.Run("limit", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name    string
			val     int
			maxSize int
			wantErr bool
		}{
			{name: "min", val: minPageSize, maxSize: maxFundsPageSize},
			{name: "funds_max", val: maxFundsPageSize, maxSize: maxFundsPageSize},
			{name: "data_max", val: maxDataPageSize, maxSize: maxDataPageSize},
			{name: "zero", val: 0, maxSize: maxFundsPageSize, wantErr: true},
			{name: "negative", val: -5, maxSize: maxFundsPageSize, wantErr: true},
			{name: "more_than_funds_max", val: maxFundsPageSize + 1, maxSize: maxFundsPageSize, wantErr: true},
			{name: "more_than_data_max", val: maxDataPageSize + 1, maxSize: maxDataPageSize, wantErr: true},
		} {
			err := validateLimit(tc.val, minPageSize, tc.maxSize, "funds.search", "page_size")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Errorf("validateLimit(%d, %d, %d) err = %v, want ErrInvalidArgument", tc.val, minPageSize, tc.maxSize, err)
				}
			} else if err != nil {
				t.Errorf("validateLimit(%d, %d, %d) unexpected error: %v", tc.val, minPageSize, tc.maxSize, err)
			}
		}
	})
}

func TestValidateQuery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "plain", in: "SBI", want: "SBI"},
		{name: "trimmed", in: "  \tLiquid\n ", want: "Liquid"},
		{name: "empty", in: "", wantErr: true},
		{name: "whitespace_only", in: " \t\r\n ", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateQuery(tc.in, "funds.search", "q")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("validateQuery(%q) err = %v, want ErrInvalidArgument", tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateQuery(%q) unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("validateQuery(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidateQueryLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		minLen  int
		maxLen  int
		want    string
		wantErr bool
	}{
		{name: "valid_min", in: "sb", minLen: 2, maxLen: 200, want: "sb"},
		{name: "valid_trimmed", in: "  sbi liquid  ", minLen: 2, maxLen: 200, want: "sbi liquid"},
		{name: "valid_max", in: strings.Repeat("a", 80), minLen: 0, maxLen: 80, want: strings.Repeat("a", 80)},
		{name: "multibyte_rune_count", in: "₹₹", minLen: 2, maxLen: 2, want: "₹₹"},
		{name: "empty", in: "", minLen: 2, maxLen: 200, wantErr: true},
		{name: "spaces_only", in: "   ", minLen: 2, maxLen: 200, wantErr: true},
		{name: "too_short_after_trim", in: " a ", minLen: 2, maxLen: 200, wantErr: true},
		{name: "too_long", in: strings.Repeat("a", 81), minLen: 0, maxLen: 80, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateQueryLength(tc.in, tc.minLen, tc.maxLen, "funds.search", "q")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("validateQueryLength(%q, %d, %d) err = %v, want ErrInvalidArgument", tc.in, tc.minLen, tc.maxLen, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateQueryLength(%q, %d, %d) unexpected error: %v", tc.in, tc.minLen, tc.maxLen, err)
			}
			if got != tc.want {
				t.Errorf("validateQueryLength(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidatePathSegment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "isin", in: "INF200K01LJ4", want: "INF200K01LJ4"},
		{name: "trimmed", in: "  INF200K01LJ4  ", want: "INF200K01LJ4"},
		{name: "slug", in: "debt-scheme-liquid-fund", want: "debt-scheme-liquid-fund"},
		{name: "escapes_space", in: "debt fund", want: "debt%20fund"},
		{name: "escapes_slash", in: "A/B", want: "A%2FB"},
		{name: "escapes_specials", in: "A#1?x=2%3", want: "A%231%3Fx=2%253"},
		{name: "contains_dots_allowed", in: "a..b", want: "a..b"},
		{name: "empty", in: "", wantErr: true},
		{name: "spaces_only", in: "   ", wantErr: true},
		{name: "single_dot", in: ".", wantErr: true},
		{name: "single_dot_padded", in: " . ", wantErr: true},
		{name: "double_dot", in: "..", wantErr: true},
		{name: "double_dot_padded", in: " .. ", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validatePathSegment(tc.in, "funds.get", "id")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("validatePathSegment(%q) err = %v, want ErrInvalidArgument", tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("validatePathSegment(%q) unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("validatePathSegment(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidateIDSegment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "positive_scheme_code", in: "100641", want: "100641"},
		{name: "min_positive", in: "1", want: "1"},
		{name: "trimmed_positive", in: "  28  ", want: "28"},
		{name: "plus_positive", in: "+28", want: "+28"},
		{name: "positive_overflow", in: "99999999999999999999999999999", want: "99999999999999999999999999999"},
		{name: "isin", in: "INF200K01LJ4", want: "INF200K01LJ4"},
		{name: "trimmed_isin", in: "  INF200K01LJ4  ", want: "INF200K01LJ4"},
		{name: "slug", in: "debt-scheme-10-year-constant-maturity-gilt-fund", want: "debt-scheme-10-year-constant-maturity-gilt-fund"},
		{name: "slug_with_leading_digits", in: "10-year-gilt", want: "10-year-gilt"},
		{name: "escapes_space", in: "debt fund", want: "debt%20fund"},
		{name: "escapes_slash", in: "A/B", want: "A%2FB"},
		{name: "empty", in: "", wantErr: true},
		{name: "spaces_only", in: "   ", wantErr: true},
		{name: "single_dot", in: ".", wantErr: true},
		{name: "double_dot", in: "..", wantErr: true},
		{name: "zero", in: "0", wantErr: true},
		{name: "zero_trimmed", in: "  0  ", wantErr: true},
		{name: "multi_zero", in: "000", wantErr: true},
		{name: "negative_zero", in: "-0", wantErr: true},
		{name: "positive_zero", in: "+0", wantErr: true},
		{name: "negative_one", in: "-1", wantErr: true},
		{name: "negative_trimmed", in: "  -100  ", wantErr: true},
		{name: "negative_overflow", in: "-99999999999999999999999999999", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateIDSegment(tc.in, "categories.funds", "id_or_slug")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("validateIDSegment(%q) err = %v, want ErrInvalidArgument", tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateIDSegment(%q) unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("validateIDSegment(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidateAllowed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		allowed []string
		want    string
		wantErr bool
	}{
		{name: "plan_direct", in: "direct", allowed: allowedPlans, want: "direct"},
		{name: "plan_regular_normalized", in: "  REGULAR ", allowed: allowedPlans, want: "regular"},
		{name: "option_growth", in: "Growth", allowed: allowedOptions, want: "growth"},
		{name: "option_idcw_normalized", in: " IDCW ", allowed: allowedOptions, want: "idcw"},
		{name: "empty", in: "", allowed: allowedPlans, wantErr: true},
		{name: "unknown_plan", in: "institutional", allowed: allowedPlans, wantErr: true},
		{name: "unknown_option", in: "bonus", allowed: allowedOptions, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateAllowed(tc.in, tc.allowed, "funds.plan", "plan")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("validateAllowed(%q) err = %v, want ErrInvalidArgument", tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateAllowed(%q) unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("validateAllowed(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidateDate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "valid", in: "2026-12-05", want: "2026-12-05"},
		{name: "leap_day", in: "2024-02-29", want: "2024-02-29"},
		{name: "trimmed", in: "  2026-01-01  ", want: "2026-01-01"},
		{name: "empty", in: "", wantErr: true},
		{name: "non_leap_feb_29", in: "2025-02-29", wantErr: true},
		{name: "invalid_day", in: "2026-04-31", wantErr: true},
		{name: "unpadded", in: "2026-8-1", wantErr: true},
		{name: "slash_separator", in: "2026/12/05", wantErr: true},
		{name: "month_only", in: "2026-12", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateDate(tc.in, "dates.navs", "nav_date")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("validateDate(%q) err = %v, want ErrInvalidArgument", tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateDate(%q) unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("validateDate(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidateDateRange(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		start     string
		startSet  bool
		end       string
		endSet    bool
		wantStart string
		wantEnd   string
		wantErr   bool
	}{
		{name: "neither_set_ignores_values", start: "bad", startSet: false, end: "bad", endSet: false},
		{name: "start_only_valid", start: " 2026-01-01 ", startSet: true, wantStart: "2026-01-01"},
		{name: "end_only_valid", end: " 2026-01-31 ", endSet: true, wantEnd: "2026-01-31"},
		{name: "start_before_end", start: "2026-01-01", startSet: true, end: "2026-01-31", endSet: true, wantStart: "2026-01-01", wantEnd: "2026-01-31"},
		{name: "start_equals_end", start: "2026-01-15", startSet: true, end: "2026-01-15", endSet: true, wantStart: "2026-01-15", wantEnd: "2026-01-15"},
		{name: "start_after_end", start: "2026-02-01", startSet: true, end: "2026-01-31", endSet: true, wantErr: true},
		{name: "invalid_start", start: "2026-99-01", startSet: true, end: "2026-01-31", endSet: true, wantErr: true},
		{name: "invalid_end", start: "2026-01-01", startSet: true, end: "not-a-date", endSet: true, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotStart, gotEnd, err := validateDateRange(tc.start, tc.startSet, tc.end, tc.endSet, "nav.get")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("validateDateRange(%q, %t, %q, %t) err = %v, want ErrInvalidArgument", tc.start, tc.startSet, tc.end, tc.endSet, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateDateRange(%q, %t, %q, %t) unexpected error: %v", tc.start, tc.startSet, tc.end, tc.endSet, err)
			}
			if gotStart != tc.wantStart || gotEnd != tc.wantEnd {
				t.Errorf("validateDateRange() = (%q, %q), want (%q, %q)", gotStart, gotEnd, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

func TestValidateOutputPointer(t *testing.T) {
	t.Parallel()

	var (
		structVal struct{ Name string }
		sliceVal  []int
		mapVal    map[string]int
		anyVal    any
		typedNil  *int
	)

	tests := []struct {
		name    string
		out     any
		wantErr bool
	}{
		{name: "struct_pointer", out: &structVal},
		{name: "slice_pointer", out: &sliceVal},
		{name: "map_pointer", out: &mapVal},
		{name: "any_pointer", out: &anyVal},
		{name: "untyped_nil", out: nil, wantErr: true},
		{name: "typed_nil_pointer", out: typedNil, wantErr: true},
		{name: "struct_value", out: structVal, wantErr: true},
		{name: "int_value", out: 42, wantErr: true},
		{name: "slice_value", out: []int{1}, wantErr: true},
		{name: "map_value", out: map[string]int{"a": 1}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateOutputPointer(tc.out, "get")
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Errorf("validateOutputPointer(%s) err = %v, want ErrInvalidArgument", tc.name, err)
				}
				return
			}
			if err != nil {
				t.Errorf("validateOutputPointer(%s) unexpected error: %v", tc.name, err)
			}
		})
	}
}
