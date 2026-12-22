package mfnav

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestAPIError_Error(t *testing.T) {
	t.Parallel()

	var nilErr *APIError
	if got, want := nilErr.Error(), "mfnav: api error (<nil>)"; got != want {
		t.Errorf("(*APIError)(nil).Error() = %q, want %q", got, want)
	}

	withMsg := &APIError{StatusCode: http.StatusNotFound, Message: "Scheme not found"}
	if got, want := withMsg.Error(), "mfnav: api error (status 404): Scheme not found"; got != want {
		t.Errorf("APIError.Error() = %q, want %q", got, want)
	}

	withoutMsg := &APIError{StatusCode: 599}
	if got, want := withoutMsg.Error(), "mfnav: api error (status 599)"; got != want {
		t.Errorf("APIError.Error() = %q, want %q", got, want)
	}
}

func TestAPIError_Is(t *testing.T) {
	t.Parallel()

	allSentinels := []error{
		ErrBadRequest,
		ErrUnauthorized,
		ErrForbidden,
		ErrNotFound,
		ErrConflict,
		ErrUnprocessableContent,
		ErrTooManyRequests,
		ErrServer,
		ErrInvalidConfig,
		ErrInvalidArgument,
		ErrResponseTooLarge,
	}

	t.Run("nil_receiver", func(t *testing.T) {
		t.Parallel()
		var nilErr *APIError
		for _, target := range allSentinels {
			if nilErr.Is(target) {
				t.Errorf("(*APIError)(nil).Is(%v) = true, want false", target)
			}
		}
	})

	tests := []struct {
		name   string
		status int
		want   error
	}{
		{name: "400", status: http.StatusBadRequest, want: ErrBadRequest},
		{name: "401", status: http.StatusUnauthorized, want: ErrUnauthorized},
		{name: "403", status: http.StatusForbidden, want: ErrForbidden},
		{name: "404", status: http.StatusNotFound, want: ErrNotFound},
		{name: "409", status: http.StatusConflict, want: ErrConflict},
		{name: "422", status: http.StatusUnprocessableEntity, want: ErrUnprocessableContent},
		{name: "429", status: http.StatusTooManyRequests, want: ErrTooManyRequests},
		{name: "500", status: http.StatusInternalServerError, want: ErrServer},
		{name: "502", status: http.StatusBadGateway, want: ErrServer},
		{name: "503", status: http.StatusServiceUnavailable, want: ErrServer},
		{name: "599", status: 599, want: ErrServer},
		{name: "418_no_sentinel", status: http.StatusTeapot, want: nil},
		{name: "499_no_sentinel", status: 499, want: nil},
		{name: "600_no_sentinel", status: 600, want: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wrapped := fmt.Errorf("request failed: %w", &APIError{StatusCode: tc.status})
			for _, target := range allSentinels {
				wantMatch := target == tc.want
				if got := errors.Is(wrapped, target); got != wantMatch {
					t.Errorf("errors.Is(status %d, %v) = %t, want %t", tc.status, target, got, wantMatch)
				}
			}
			if ae, ok := errors.AsType[*APIError](wrapped); !ok || ae.StatusCode != tc.status {
				t.Errorf("errors.AsType[*APIError](status %d) = (%v, %t), want StatusCode %d", tc.status, ae, ok, tc.status)
			}
		})
	}
}

func TestNewAPIError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		status         int
		headers        http.Header
		body           string
		wantMessage    string
		wantDetail     string
		wantRetryAfter time.Duration
	}{
		{
			name:        "string_detail_trimmed",
			status:      http.StatusNotFound,
			body:        `{"detail": "  scheme not found  "}`,
			wantMessage: "scheme not found",
			wantDetail:  `"  scheme not found  "`,
		},
		{
			name:        "conflict_409_structured_detail",
			status:      http.StatusConflict,
			body:        `{"detail": {"message": "Ambiguous ISIN", "scheme_codes": [100641, 100642]}}`,
			wantMessage: `{"message":"Ambiguous ISIN","scheme_codes":[100641,100642]}`,
			wantDetail:  `{"message": "Ambiguous ISIN", "scheme_codes": [100641, 100642]}`,
		},
		{
			name:   "structured_422_array_compacted",
			status: http.StatusUnprocessableEntity,
			body: `{
				"detail": [
					{"loc": ["query", "page_size"], "msg": "Input should be less than or equal to 500"}
				]
			}`,
			wantMessage: `[{"loc":["query","page_size"],"msg":"Input should be less than or equal to 500"}]`,
			wantDetail:  "[\n\t\t\t\t\t{\"loc\": [\"query\", \"page_size\"], \"msg\": \"Input should be less than or equal to 500\"}\n\t\t\t\t]",
		},
		{
			name:        "null_detail_uses_status_text",
			status:      http.StatusBadRequest,
			body:        `{"detail": null}`,
			wantMessage: http.StatusText(http.StatusBadRequest),
		},
		{
			name:        "empty_string_detail_uses_status_text",
			status:      http.StatusUnauthorized,
			body:        `{"detail": "   "}`,
			wantMessage: http.StatusText(http.StatusUnauthorized),
			wantDetail:  `"   "`,
		},
		{
			name:        "missing_detail_uses_status_text",
			status:      http.StatusForbidden,
			body:        `{"error": "denied"}`,
			wantMessage: http.StatusText(http.StatusForbidden),
		},
		{
			name:        "non_json_body",
			status:      http.StatusBadGateway,
			body:        `<html>502 Bad Gateway</html>`,
			wantMessage: http.StatusText(http.StatusBadGateway),
		},
		{
			name:        "empty_body_unknown_status",
			status:      599,
			body:        "",
			wantMessage: "",
		},
		{
			name:           "retry_after_header",
			status:         http.StatusTooManyRequests,
			headers:        http.Header{"Retry-After": {"42"}},
			body:           `{"detail":"rate limit exceeded"}`,
			wantMessage:    "rate limit exceeded",
			wantDetail:     `"rate limit exceeded"`,
			wantRetryAfter: 42 * time.Second,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			raw := []byte(tc.body)
			got := newAPIError(tc.status, tc.headers, raw)

			// Mutate input slice to verify APIError.Body is an independent copy.
			if len(raw) > 0 {
				raw[0] = 'X'
			}

			if got.StatusCode != tc.status {
				t.Errorf("newAPIError().StatusCode = %d, want %d", got.StatusCode, tc.status)
			}
			if got.Message != tc.wantMessage {
				t.Errorf("newAPIError().Message = %q, want %q", got.Message, tc.wantMessage)
			}
			if string(got.Detail) != tc.wantDetail {
				t.Errorf("newAPIError().Detail = %q, want %q", string(got.Detail), tc.wantDetail)
			}
			if got.RetryAfter != tc.wantRetryAfter {
				t.Errorf("newAPIError().RetryAfter = %s, want %s", got.RetryAfter, tc.wantRetryAfter)
			}
			if !bytes.Equal(got.Body, []byte(tc.body)) {
				t.Errorf("newAPIError().Body = %q, want %q", got.Body, tc.body)
			}
		})
	}
}

func TestParseRetryAfter(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		after string
		want  time.Duration
	}{
		{name: "empty", after: "", want: 0},
		{name: "spaces_only", after: "   ", want: 0},
		{name: "positive_seconds", after: "15", want: 15 * time.Second},
		{name: "trimmed_seconds", after: "  90  ", want: 90 * time.Second},
		{name: "zero_seconds", after: "0", want: 0},
		{name: "negative_seconds", after: "-5", want: 0},
		{name: "max_valid_seconds", after: strconv.FormatInt(maxRetryAfterSeconds, 10), want: time.Duration(maxRetryAfterSeconds) * time.Second},
		{name: "overflow_seconds", after: strconv.FormatInt(maxRetryAfterSeconds+1, 10), want: 0},
		{name: "huge_int", after: "999999999999999999999999", want: 0},
		{name: "http_date_future", after: now.Add(45 * time.Second).Format(http.TimeFormat), want: 45 * time.Second},
		{name: "http_date_now", after: now.Format(http.TimeFormat), want: 0},
		{name: "http_date_past", after: now.Add(-10 * time.Second).Format(http.TimeFormat), want: 0},
		{name: "invalid_float", after: "1.5", want: 0},
		{name: "invalid_text", after: "soon", want: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := parseRetryAfter(tc.after, now); got != tc.want {
				t.Errorf("parseRetryAfter(%q, now) = %s, want %s", tc.after, got, tc.want)
			}
		})
	}
}
