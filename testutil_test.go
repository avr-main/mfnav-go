package mfnav_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/avr-main/mfnav-go"
)

// newTestClient starts an httptest server and returns a Client configured with retries disabled.
func newTestClient(t *testing.T, handler http.HandlerFunc, extraOpts ...mfnav.Option) *mfnav.Client {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	opts := make([]mfnav.Option, 0, len(extraOpts)+2)
	opts = append(opts, mfnav.WithBaseURL(srv.URL), mfnav.WithRetries(0))
	opts = append(opts, extraOpts...)

	client, err := mfnav.NewClient(opts...)
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}
	return client
}

// newZeroNetworkClient returns a Client whose test server fails the test on any HTTP request.
func newZeroNetworkClient(t *testing.T) *mfnav.Client {
	t.Helper()

	return newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected HTTP request: %s %s", r.Method, r.URL.RequestURI())
		w.WriteHeader(http.StatusInternalServerError)
	})
}

// writeJSON writes an HTTP JSON response with the given status code and raw payload.
func writeJSON(t *testing.T, w http.ResponseWriter, status int, payload string) {
	t.Helper()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write([]byte(payload)); err != nil {
		t.Errorf("write JSON response: %v", err)
	}
}

// assertRequest verifies GET method, standard SDK headers, exact path and exact query values.
func assertRequest(t *testing.T, r *http.Request, wantPath string, wantQuery map[string]string) {
	t.Helper()

	if r.Method != http.MethodGet {
		t.Errorf("HTTP method = %q, want %q", r.Method, http.MethodGet)
	}
	if r.URL.Path != wantPath {
		t.Errorf("URL path = %q, want %q", r.URL.Path, wantPath)
	}
	if got := r.Header.Get("Accept"); got != "application/json" {
		t.Errorf("Accept header = %q, want %q", got, "application/json")
	}
	if got := r.Header.Get("User-Agent"); got == "" {
		t.Error("User-Agent header is empty, want non-empty")
	}

	q := r.URL.Query()
	if len(q) != len(wantQuery) {
		t.Errorf("query params = %v (len %d), want %v (len %d)", q, len(q), wantQuery, len(wantQuery))
		return
	}
	for k, want := range wantQuery {
		vals, ok := q[k]
		if !ok || len(vals) != 1 || vals[0] != want {
			t.Errorf("query[%q] = %v, want [%q]", k, vals, want)
		}
	}
}

// assertEqual fails the test when got does not equal want.
func assertEqual[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()

	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

// assertPtrEqual fails the test when got is nil or *got does not equal want.
func assertPtrEqual[T comparable](t *testing.T, name string, got *T, want T) {
	t.Helper()

	if got == nil {
		t.Errorf("%s = nil, want %v", name, want)
		return
	}
	if *got != want {
		t.Errorf("*%s = %v, want %v", name, *got, want)
	}
}

// assertPtrNil fails the test when got is non-nil.
func assertPtrNil[T any](t *testing.T, name string, got *T) {
	t.Helper()

	if got != nil {
		t.Errorf("%s = %v, want nil", name, *got)
	}
}

// assertAPIError verifies that err unwraps to *mfnav.APIError with the expected status and sentinel.
func assertAPIError(t *testing.T, err error, wantStatus int, wantSentinel error) *mfnav.APIError {
	t.Helper()

	if err == nil {
		t.Fatalf("err = nil, want *APIError (status %d)", wantStatus)
	}
	if wantSentinel != nil && !errors.Is(err, wantSentinel) {
		t.Errorf("errors.Is(%v, %v) = false, want true", err, wantSentinel)
	}
	apiErr, ok := errors.AsType[*mfnav.APIError](err)
	if !ok {
		t.Fatalf("err type = %T, want *mfnav.APIError", err)
	}
	if apiErr.StatusCode != wantStatus {
		t.Errorf("APIError.StatusCode = %d, want %d", apiErr.StatusCode, wantStatus)
	}
	return apiErr
}
