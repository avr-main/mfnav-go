package mfnav_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/avr-main/mfnav-go"
)

func TestNAVGet_DoDecoding(t *testing.T) {
	t.Parallel()

	t.Run("scheme_code_default_params_and_full_decoding", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/nav/100641", map[string]string{
				"page":      "1",
				"page_size": "250",
			})
			writeJSON(t, w, http.StatusOK, `{
				"fund_details": {
					"scheme_code": 100641,
					"scheme_name": "SBI ULTRA SHORT TERM FUND - REGULAR PLAN - GROWTH",
					"fund_house": "SBI Mutual Fund",
					"plan_type": "Regular",
					"option_type": "Growth",
					"isin": "INF200K01LJ4",
					"isin_reinvest": null,
					"category": "Debt Scheme",
					"sub_category": "Ultra Short Term Fund"
				},
				"data": [
					{
						"nav_date": "2026-12-22",
						"nav": 6530.9969,
						"day_change_pct": -0.0037
					},
					{
						"nav_date": "2026-12-21",
						"nav": 6531.2404,
						"day_change_pct": 0.0
					},
					{
						"nav_date": "2006-04-01",
						"nav": 15.7196,
						"day_change_pct": null
					}
				],
				"total": 246,
				"page": 1,
				"page_size": 250,
				"disclaimer": "Verify figures with AMFI."
			}`)
		})

		page, err := client.NAV.Get(" 100641 ").Do(t.Context())
		if err != nil {
			t.Fatalf("NAV.Get().Do() unexpected error: %v", err)
		}
		assertEqual(t, "FundDetails.SchemeCode", page.FundDetails.SchemeCode, 100641)
		assertEqual(t, "FundDetails.FundHouse", page.FundDetails.FundHouse, "SBI Mutual Fund")
		assertPtrEqual(t, "FundDetails.ISIN", page.FundDetails.ISIN, "INF200K01LJ4")
		assertPtrNil(t, "FundDetails.ISINReinvest", page.FundDetails.ISINReinvest)
		assertPtrEqual(t, "FundDetails.SubCategory", page.FundDetails.SubCategory, "Ultra Short Term Fund")

		assertEqual(t, "Total", page.Total, 246)
		assertEqual(t, "Page", page.Page, 1)
		assertEqual(t, "PageSize", page.PageSize, 250)
		assertEqual(t, "Disclaimer", page.Disclaimer, "Verify figures with AMFI.")
		assertEqual(t, "HasNext", page.HasNext(), true)

		if len(page.Data) != 3 {
			t.Fatalf("len(Data) = %d, want 3", len(page.Data))
		}
		assertEqual(t, "Data[0].NAVDate", page.Data[0].NAVDate, "2026-12-22")
		assertEqual(t, "Data[0].NAV", page.Data[0].NAV, 6530.9969)
		assertPtrEqual(t, "Data[0].DayChangePct", page.Data[0].DayChangePct, -0.0037)
		assertPtrEqual(t, "Data[1].DayChangePct zero distinct from nil", page.Data[1].DayChangePct, 0.0)
		assertEqual(t, "Data[2].NAVDate", page.Data[2].NAVDate, "2006-04-01")
		assertPtrNil(t, "Data[2].DayChangePct", page.Data[2].DayChangePct)

		var nilPage *mfnav.NAVHistoryPage
		assertEqual(t, "nil NAVHistoryPage.HasNext", nilPage.HasNext(), false)
	})

	t.Run("isin_with_date_range_and_same_day_bounds", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/nav/INF200K01LJ4", map[string]string{
				"start_date": "2026-12-22",
				"end_date":   "2026-12-22",
				"page":       "1",
				"page_size":  "10000",
			})
			writeJSON(t, w, http.StatusOK, `{
				"fund_details": {"scheme_code": 100641},
				"data": [{"nav_date": "2026-12-22", "nav": 6530.9969, "day_change_pct": -0.0037}],
				"total": 1,
				"page": 1,
				"page_size": 10000
			}`)
		})

		page, err := client.NAV.Get(" INF200K01LJ4 ").
			StartDate(" 2026-12-22 ").
			EndDate(" 2026-12-22 ").
			PageSize(10_000).
			Do(t.Context())
		if err != nil {
			t.Fatalf("NAV.Get(ISIN).Do() unexpected error: %v", err)
		}
		assertEqual(t, "len(Data)", len(page.Data), 1)
		assertEqual(t, "HasNext", page.HasNext(), false)
	})
}

func TestNAVGet_BuilderImmutability(t *testing.T) {
	t.Parallel()

	var seen []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RawQuery)
		writeJSON(t, w, http.StatusOK, `{"fund_details":{"scheme_code":100641},"data":[],"total":0,"page":1,"page_size":250}`)
	})

	base := client.NAV.Get("100641")
	startOnly := base.StartDate("2026-01-01")
	endOnly := base.EndDate("2026-12-22")
	paged := base.Page(2).PageSize(50)

	if _, err := base.Do(t.Context()); err != nil {
		t.Fatalf("base.Do() unexpected error: %v", err)
	}
	if _, err := startOnly.Do(t.Context()); err != nil {
		t.Fatalf("startOnly.Do() unexpected error: %v", err)
	}
	if _, err := endOnly.Do(t.Context()); err != nil {
		t.Fatalf("endOnly.Do() unexpected error: %v", err)
	}
	if _, err := paged.Do(t.Context()); err != nil {
		t.Fatalf("paged.Do() unexpected error: %v", err)
	}

	want := []string{
		"page=1&page_size=250",
		"page=1&page_size=250&start_date=2026-01-01",
		"end_date=2026-12-22&page=1&page_size=250",
		"page=2&page_size=50",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("observed queries = %v, want %v", seen, want)
	}
}

func TestNAVGet_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilSvc *mfnav.NAVService
	var zero mfnav.RequestNAVHistory

	tests := []struct {
		name string
		call func() error
	}{
		{name: "zero_value", call: func() error { _, err := zero.Do(t.Context()); return err }},
		{name: "nil_service", call: func() error { _, err := nilSvc.Get("100641").Do(t.Context()); return err }},
		{name: "nil_context", call: func() error { _, err := client.NAV.Get("100641").Do(nilCtx); return err }},
		{name: "empty_id", call: func() error { _, err := client.NAV.Get("").Do(t.Context()); return err }},
		{name: "whitespace_id", call: func() error { _, err := client.NAV.Get("   ").Do(t.Context()); return err }},
		{name: "dot_segment", call: func() error { _, err := client.NAV.Get(".").Do(t.Context()); return err }},
		{name: "dotdot_segment", call: func() error { _, err := client.NAV.Get("..").Do(t.Context()); return err }},
		{name: "zero_code", call: func() error { _, err := client.NAV.Get("0").Do(t.Context()); return err }},
		{name: "negative_code", call: func() error { _, err := client.NAV.Get("-100641").Do(t.Context()); return err }},
		{name: "negative_overflow", call: func() error { _, err := client.NAV.Get("-99999999999999999999999").Do(t.Context()); return err }},
		{name: "empty_start_date", call: func() error { _, err := client.NAV.Get("100641").StartDate("").Do(t.Context()); return err }},
		{name: "malformed_start_date", call: func() error { _, err := client.NAV.Get("100641").StartDate("2026-1-01").Do(t.Context()); return err }},
		{name: "invalid_leap_start_date", call: func() error { _, err := client.NAV.Get("100641").StartDate("2026-02-29").Do(t.Context()); return err }},
		{name: "empty_end_date", call: func() error { _, err := client.NAV.Get("100641").EndDate("").Do(t.Context()); return err }},
		{name: "malformed_end_date", call: func() error { _, err := client.NAV.Get("100641").EndDate("2026/12/22").Do(t.Context()); return err }},
		{name: "start_after_end", call: func() error {
			_, err := client.NAV.Get("100641").StartDate("2026-12-22").EndDate("2026-12-21").Do(t.Context())
			return err
		}},
		{name: "page_zero", call: func() error { _, err := client.NAV.Get("100641").Page(0).Do(t.Context()); return err }},
		{name: "page_above_max", call: func() error { _, err := client.NAV.Get("100641").Page(1_000_001).Do(t.Context()); return err }},
		{name: "page_size_zero", call: func() error { _, err := client.NAV.Get("100641").PageSize(0).Do(t.Context()); return err }},
		{name: "page_size_above_max", call: func() error { _, err := client.NAV.Get("100641").PageSize(10_001).Do(t.Context()); return err }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := tc.call(); !errors.Is(err, mfnav.ErrInvalidArgument) {
				t.Errorf("%s err = %v, want ErrInvalidArgument", tc.name, err)
			}
		})
	}
}

func TestNAVGet_IterAndAll(t *testing.T) {
	t.Parallel()

	t.Run("iter_upgrades_unset_page_size_to_10000", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("page") {
			case "2":
				assertRequest(t, r, "/api/nav/100641", map[string]string{
					"start_date": "2026-01-01",
					"end_date":   "2026-12-22",
					"page":       "2",
					"page_size":  "10000",
				})
				writeJSON(t, w, http.StatusOK, `{"fund_details":{"scheme_code":100641},"data":[{"nav_date":"2026-06-02","nav":6200.1}],"total":10002,"page":2,"page_size":10000}`)
			case "3":
				assertRequest(t, r, "/api/nav/100641", map[string]string{
					"start_date": "2026-01-01",
					"end_date":   "2026-12-22",
					"page":       "3",
					"page_size":  "10000",
				})
				writeJSON(t, w, http.StatusOK, `{"fund_details":{"scheme_code":100641},"data":[{"nav_date":"2026-06-01","nav":6199.9}],"total":10002,"page":3,"page_size":10000}`)
			default:
				t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		})

		var dates []string
		for pt, err := range client.NAV.Get("100641").StartDate("2026-01-01").EndDate("2026-12-22").Page(2).Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() unexpected error: %v", err)
			}
			dates = append(dates, pt.NAVDate)
		}
		if !slices.Equal(dates, []string{"2026-06-02", "2026-06-01"}) {
			t.Errorf("Iter() dates = %v, want [2026-06-02 2026-06-01]", dates)
		}
	})

	t.Run("iter_explicit_page_size_and_early_break", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			assertRequest(t, r, "/api/nav/100641", map[string]string{
				"page":      "1",
				"page_size": "2",
			})
			writeJSON(t, w, http.StatusOK, `{"fund_details":{"scheme_code":100641},"data":[{"nav_date":"2026-12-22","nav":6530.9},{"nav_date":"2026-12-21","nav":6531.2}],"total":10,"page":1,"page_size":2}`)
		})

		var dates []string
		for pt, err := range client.NAV.Get("100641").PageSize(2).Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() unexpected error: %v", err)
			}
			dates = append(dates, pt.NAVDate)
			break
		}
		if !slices.Equal(dates, []string{"2026-12-22"}) {
			t.Errorf("dates = %v, want [2026-12-22]", dates)
		}
		assertEqual(t, "HTTP calls", calls.Load(), int32(1))
	})

	t.Run("all_overrides_page_and_page_size", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("page") {
			case "1":
				assertRequest(t, r, "/api/nav/100641", map[string]string{
					"start_date": "2026-01-01",
					"page":       "1",
					"page_size":  "10000",
				})
				writeJSON(t, w, http.StatusOK, `{"fund_details":{"scheme_code":100641},"data":[{"nav_date":"2026-12-22","nav":6530.9},{"nav_date":"2026-12-21","nav":6531.2}],"total":10001,"page":1,"page_size":10000}`)
			case "2":
				assertRequest(t, r, "/api/nav/100641", map[string]string{
					"start_date": "2026-01-01",
					"page":       "2",
					"page_size":  "10000",
				})
				writeJSON(t, w, http.StatusOK, `{"fund_details":{"scheme_code":100641},"data":[{"nav_date":"2026-01-01","nav":6100.0}],"total":10001,"page":2,"page_size":10000}`)
			default:
				t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		})

		got, err := client.NAV.Get("100641").StartDate("2026-01-01").Page(4).PageSize(2).All(t.Context())
		if err != nil {
			t.Fatalf("All() unexpected error: %v", err)
		}
		dates := make([]string, len(got))
		for i, pt := range got {
			dates[i] = pt.NAVDate
		}
		if !slices.Equal(dates, []string{"2026-12-22", "2026-12-21", "2026-01-01"}) {
			t.Errorf("All() dates = %v, want [2026-12-22 2026-12-21 2026-01-01]", dates)
		}
	})

	t.Run("all_discards_partial_results_on_page_2_error", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" {
				writeJSON(t, w, http.StatusOK, `{"fund_details":{"scheme_code":100641},"data":[{"nav_date":"2026-12-22","nav":6530.9}],"total":10001,"page":1,"page_size":10000}`)
				return
			}
			writeJSON(t, w, http.StatusConflict, `{"detail":{"candidates":[100641,100642]}}`)
		})

		got, err := client.NAV.Get("INF200K01LJ4").All(t.Context())
		assertAPIError(t, err, http.StatusConflict, mfnav.ErrConflict)
		if got != nil {
			t.Errorf("All() slice on error = %v, want nil", got)
		}
	})
}

func TestNAVGet_HTTPErrors(t *testing.T) {
	t.Parallel()

	t.Run("conflict_ambiguous_isin", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusConflict, `{"detail":{"message":"Ambiguous ISIN","candidates":[100641,100642]}}`)
		})

		_, err := client.NAV.Get("INF200K01LJ4").Do(t.Context())
		apiErr := assertAPIError(t, err, http.StatusConflict, mfnav.ErrConflict)

		var detail struct {
			Candidates []int `json:"candidates"`
		}
		if err := json.Unmarshal(apiErr.Detail, &detail); err != nil {
			t.Fatalf("json.Unmarshal(APIError.Detail) unexpected error: %v", err)
		}
		if !slices.Equal(detail.Candidates, []int{100641, 100642}) {
			t.Errorf("candidates = %v, want [100641 100642]", detail.Candidates)
		}
	})

	t.Run("not_found", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusNotFound, `{"detail":"Scheme not found"}`)
		})
		_, err := client.NAV.Get("999999").Do(t.Context())
		assertAPIError(t, err, http.StatusNotFound, mfnav.ErrNotFound)
	})

	t.Run("unprocessable_content", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusUnprocessableEntity, `{"detail":[{"loc":["query","start_date"],"msg":"invalid"}]}`)
		})
		_, err := client.NAV.Get("100641").Do(t.Context())
		assertAPIError(t, err, http.StatusUnprocessableEntity, mfnav.ErrUnprocessableContent)
	})

	t.Run("too_many_requests_with_retry_after", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "45")
			writeJSON(t, w, http.StatusTooManyRequests, `{"detail":"Rate limit exceeded"}`)
		})

		_, err := client.NAV.Get("100641").Do(t.Context())
		apiErr := assertAPIError(t, err, http.StatusTooManyRequests, mfnav.ErrTooManyRequests)
		assertEqual(t, "APIError.RetryAfter", apiErr.RetryAfter, 45*time.Second)
	})

	t.Run("response_too_large", func(t *testing.T) {
		t.Parallel()
		oversized := `{"disclaimer":"` + strings.Repeat("a", 1<<20) + `"}`
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusOK, oversized)
		}, mfnav.WithResponseSizeMB(1))

		_, err := client.NAV.Get("100641").Do(t.Context())
		if !errors.Is(err, mfnav.ErrResponseTooLarge) {
			t.Errorf("NAV.Get().Do() err = %v, want ErrResponseTooLarge", err)
		}
	})
}
