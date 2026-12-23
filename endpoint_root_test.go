package mfnav_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/avr-main/mfnav-go"
)

func TestClientGet_SuccessAndQueryEncoding(t *testing.T) {
	t.Parallel()

	t.Run("trailing_slash_and_query_methods", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("HTTP method = %q, want GET", r.Method)
			}
			if r.URL.Path != "/api/categories/" {
				t.Errorf("URL path = %q, want %q", r.URL.Path, "/api/categories/")
			}
			q := r.URL.Query()
			if got := q["single"]; !slices.Equal(got, []string{"updated"}) {
				t.Errorf("query[single] = %v, want [updated]", got)
			}
			if got := q["tag"]; !slices.Equal(got, []string{"alpha", "beta"}) {
				t.Errorf("query[tag] = %v, want [alpha beta]", got)
			}
			if got := q["merged"]; !slices.Equal(got, []string{"one", "two"}) {
				t.Errorf("query[merged] = %v, want [one two]", got)
			}
			if got := q["keep"]; !slices.Equal(got, []string{"yes"}) {
				t.Errorf("query[keep] = %v, want [yes]", got)
			}
			writeJSON(t, w, http.StatusOK, `{"ok":true,"count":3}`)
		})

		var out struct {
			OK    bool `json:"ok"`
			Count int  `json:"count"`
		}
		err := client.Get("api/categories/").
			Param("single", "initial").
			Param("single", "updated").
			Param("keep", "yes").
			AddParam("tag", "alpha").
			AddParam("tag", "beta").
			Query(nil).
			Query(url.Values{}).
			Query(url.Values{"merged": {"one", "two"}}).
			Do(t.Context(), &out)
		if err != nil {
			t.Fatalf("Get.Do() unexpected error: %v", err)
		}
		assertEqual(t, "out.OK", out.OK, true)
		assertEqual(t, "out.Count", out.Count, 3)
	})

	t.Run("query_replaces_matching_keys", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/date/latest", map[string]string{
				"a": "replaced",
				"b": "kept",
			})
			writeJSON(t, w, http.StatusOK, `{"latest_nav_date":"2026-12-22"}`)
		})

		var out mfnav.LatestDate
		err := client.Get("  /api/date/latest  ").
			Param("a", "old").
			Param("b", "kept").
			Query(url.Values{"a": {"replaced"}}).
			Do(t.Context(), &out)
		if err != nil {
			t.Fatalf("Get.Do() unexpected error: %v", err)
		}
		assertEqual(t, "out.LatestNAVDate", out.LatestNAVDate, "2026-12-22")
	})
}

func TestClientGet_BuilderImmutability(t *testing.T) {
	t.Parallel()

	var seen []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RawQuery)
		writeJSON(t, w, http.StatusOK, `{}`)
	})

	input := url.Values{"k": {"v1"}}
	base := client.Get("/api/test").Query(input)
	// Mutating the caller map and slice after Query must not change base.
	input["k"][0] = "mutated"
	input["extra"] = []string{"bad"}

	branchA := base.Param("a", "1")
	branchB := base.AddParam("k", "v2")

	var out map[string]any
	if err := base.Do(t.Context(), &out); err != nil {
		t.Fatalf("base.Do() unexpected error: %v", err)
	}
	if err := branchA.Do(t.Context(), &out); err != nil {
		t.Fatalf("branchA.Do() unexpected error: %v", err)
	}
	if err := branchB.Do(t.Context(), &out); err != nil {
		t.Fatalf("branchB.Do() unexpected error: %v", err)
	}

	want := []string{"k=v1", "a=1&k=v1", "k=v1&k=v2"}
	if !slices.Equal(seen, want) {
		t.Errorf("observed queries = %v, want %v", seen, want)
	}
}

func TestClientGet_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilClient *mfnav.Client
	var typedNil *mfnav.LatestDate

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "zero_value_builder",
			call: func() error {
				var out map[string]any
				var zero mfnav.RequestGet
				return zero.Do(t.Context(), &out)
			},
		},
		{
			name: "nil_client",
			call: func() error {
				var out map[string]any
				return nilClient.Get("/api/date/latest").Do(t.Context(), &out)
			},
		},
		{
			name: "nil_context",
			call: func() error {
				var out map[string]any
				return client.Get("/api/date/latest").Do(nilCtx, &out)
			},
		},
		{
			name: "nil_output",
			call: func() error {
				return client.Get("/api/date/latest").Do(t.Context(), nil)
			},
		},
		{
			name: "non_pointer_output",
			call: func() error {
				var out mfnav.LatestDate
				return client.Get("/api/date/latest").Do(t.Context(), out)
			},
		},
		{
			name: "typed_nil_pointer_output",
			call: func() error {
				return client.Get("/api/date/latest").Do(t.Context(), typedNil)
			},
		},
		{
			name: "empty_path",
			call: func() error {
				var out map[string]any
				return client.Get("").Do(t.Context(), &out)
			},
		},
		{
			name: "whitespace_path",
			call: func() error {
				var out map[string]any
				return client.Get("   ").Do(t.Context(), &out)
			},
		},
		{
			name: "control_char_in_path",
			call: func() error {
				var out map[string]any
				return client.Get("/api/date\nlatest").Do(t.Context(), &out)
			},
		},
		{
			name: "del_char_in_path",
			call: func() error {
				var out map[string]any
				return client.Get("/api/date\x7f").Do(t.Context(), &out)
			},
		},
		{
			name: "full_url_path",
			call: func() error {
				var out map[string]any
				return client.Get("https://mfnav.in/api/date/latest").Do(t.Context(), &out)
			},
		},
		{
			name: "scheme_relative_path",
			call: func() error {
				var out map[string]any
				return client.Get("//mfnav.in/api/date/latest").Do(t.Context(), &out)
			},
		},
		{
			name: "query_in_path",
			call: func() error {
				var out map[string]any
				return client.Get("/api/date?page=1").Do(t.Context(), &out)
			},
		},
		{
			name: "fragment_in_path",
			call: func() error {
				var out map[string]any
				return client.Get("/api/date#top").Do(t.Context(), &out)
			},
		},
		{
			name: "empty_param_key",
			call: func() error {
				var out map[string]any
				return client.Get("/api/date").Param("", "1").Do(t.Context(), &out)
			},
		},
		{
			name: "whitespace_add_param_key",
			call: func() error {
				var out map[string]any
				return client.Get("/api/date").AddParam("  ", "1").Do(t.Context(), &out)
			},
		},
		{
			name: "whitespace_query_key",
			call: func() error {
				var out map[string]any
				return client.Get("/api/date").Query(url.Values{"\t": {"1"}}).Do(t.Context(), &out)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.call()
			if !errors.Is(err, mfnav.ErrInvalidArgument) {
				t.Errorf("%s err = %v, want ErrInvalidArgument", tc.name, err)
			}
		})
	}
}

func TestClientGet_HTTPErrorsAndDecodeErrors(t *testing.T) {
	t.Parallel()

	t.Run("not_found", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusNotFound, `{"detail":"Not found"}`)
		})
		var out map[string]any
		apiErr := assertAPIError(t, client.Get("/api/missing").Do(t.Context(), &out), http.StatusNotFound, mfnav.ErrNotFound)
		assertEqual(t, "APIError.Message", apiErr.Message, "Not found")
	})

	t.Run("unprocessable_content", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusUnprocessableEntity, `{"detail":[{"loc":["query","page"],"msg":"invalid"}]}`)
		})
		var out map[string]any
		apiErr := assertAPIError(t, client.Get("/api/date").Do(t.Context(), &out), http.StatusUnprocessableEntity, mfnav.ErrUnprocessableContent)
		if len(apiErr.Detail) == 0 {
			t.Error("APIError.Detail is empty, want raw JSON validation array")
		}
	})

	t.Run("invalid_json", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusOK, `{not-json`)
		})
		var out map[string]any
		if err := client.Get("/api/date/latest").Do(t.Context(), &out); err == nil {
			t.Fatal("Get.Do() err = nil, want JSON decode error")
		}
	})

	t.Run("response_too_large", func(t *testing.T) {
		t.Parallel()
		oversized := `{"pad":"` + strings.Repeat("x", 1<<20) + `"}`
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusOK, oversized)
		}, mfnav.WithResponseSizeMB(1))

		var out map[string]any
		err := client.Get("/api/huge").Do(t.Context(), &out)
		if !errors.Is(err, mfnav.ErrResponseTooLarge) {
			t.Errorf("Get.Do() err = %v, want ErrResponseTooLarge", err)
		}
	})
}
