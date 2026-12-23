package mfnav_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/avr-main/mfnav-go"
)

func TestDatesLatest_Do(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/date/latest", nil)
			writeJSON(t, w, http.StatusOK, `{"latest_nav_date":"2026-12-22"}`)
		})

		got, err := client.Dates.Latest().Do(t.Context())
		if err != nil {
			t.Fatalf("Dates.Latest().Do() unexpected error: %v", err)
		}
		assertEqual(t, "LatestNAVDate", got.LatestNAVDate, "2026-12-22")
	})

	t.Run("server_error", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusServiceUnavailable, `{"detail":"unavailable"}`)
		})

		_, err := client.Dates.Latest().Do(t.Context())
		assertAPIError(t, err, http.StatusServiceUnavailable, mfnav.ErrServer)
	})
}

func TestDatesLatest_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilSvc *mfnav.DatesService
	var zero mfnav.RequestDatesLatest

	for _, tc := range []struct {
		name string
		call func() error
	}{
		{name: "zero_value", call: func() error { _, err := zero.Do(t.Context()); return err }},
		{name: "nil_service", call: func() error { _, err := nilSvc.Latest().Do(t.Context()); return err }},
		{name: "nil_context", call: func() error { _, err := client.Dates.Latest().Do(nilCtx); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := tc.call(); !errors.Is(err, mfnav.ErrInvalidArgument) {
				t.Errorf("%s err = %v, want ErrInvalidArgument", tc.name, err)
			}
		})
	}
}

func TestDatesNAVs_DoLatestAndByDate(t *testing.T) {
	t.Parallel()

	t.Run("latest_default_and_full_decoding", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/date", map[string]string{
				"page":      "1",
				"page_size": "250",
			})
			writeJSON(t, w, http.StatusOK, `{
				"nav_date": "2026-12-22",
				"data": [
					{
						"scheme_code": 100641,
						"scheme_name": "SBI ULTRA SHORT TERM FUND - REGULAR PLAN - GROWTH",
						"fund_house": "SBI Mutual Fund",
						"isin": "INF200K01LJ4",
						"category": "Debt Scheme",
						"sub_category": "Ultra Short Term Fund",
						"nav": 6530.9969,
						"day_change_pct": -0.0037
					},
					{
						"scheme_code": 100642,
						"scheme_name": "DAILY IDCW SCHEME",
						"fund_house": "Example AMC",
						"isin": null,
						"category": "Debt Scheme",
						"sub_category": null,
						"nav": 10.0,
						"day_change_pct": 0.0
					},
					{
						"scheme_code": 100643,
						"scheme_name": "NEW LAUNCH SCHEME",
						"fund_house": "Example AMC",
						"isin": null,
						"category": "Equity Scheme",
						"sub_category": null,
						"nav": 10.0,
						"day_change_pct": null
					}
				],
				"total": 10,
				"page": 1,
				"page_size": 250,
				"disclaimer": "Informational purposes only."
			}`)
		})

		page, err := client.Dates.NAVs().Do(t.Context())
		if err != nil {
			t.Fatalf("Dates.NAVs().Do() unexpected error: %v", err)
		}
		assertEqual(t, "NAVDate", page.NAVDate, "2026-12-22")
		assertEqual(t, "Total", page.Total, 10)
		assertEqual(t, "Page", page.Page, 1)
		assertEqual(t, "PageSize", page.PageSize, 250)
		assertEqual(t, "Disclaimer", page.Disclaimer, "Informational purposes only.")
		assertEqual(t, "HasNext", page.HasNext(), true)
		if len(page.Data) != 3 {
			t.Fatalf("len(Data) = %d, want 3", len(page.Data))
		}

		assertEqual(t, "Data[0].SchemeCode", page.Data[0].SchemeCode, 100641)
		assertPtrEqual(t, "Data[0].ISIN", page.Data[0].ISIN, "INF200K01LJ4")
		assertPtrEqual(t, "Data[0].SubCategory", page.Data[0].SubCategory, "Ultra Short Term Fund")
		assertEqual(t, "Data[0].NAV", page.Data[0].NAV, 6530.9969)
		assertPtrEqual(t, "Data[0].DayChangePct", page.Data[0].DayChangePct, -0.0037)

		assertPtrNil(t, "Data[1].ISIN", page.Data[1].ISIN)
		assertPtrNil(t, "Data[1].SubCategory", page.Data[1].SubCategory)
		assertPtrEqual(t, "Data[1].DayChangePct zero distinct from nil", page.Data[1].DayChangePct, 0.0)

		assertPtrNil(t, "Data[2].DayChangePct", page.Data[2].DayChangePct)
	})

	t.Run("by_date_and_non_trading_day", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/date/2026-12-20", map[string]string{
				"page":      "1",
				"page_size": "10000",
			})
			writeJSON(t, w, http.StatusOK, `{
				"nav_date": "2026-12-20",
				"data": [],
				"total": 0,
				"page": 1,
				"page_size": 10000,
				"disclaimer": "Informational purposes only."
			}`)
		})

		page, err := client.Dates.NAVs().Date(" 2026-12-20 ").PageSize(10_000).Do(t.Context())
		if err != nil {
			t.Fatalf("Dates.NAVs().Date().Do() unexpected error: %v", err)
		}
		assertEqual(t, "len(Data)", len(page.Data), 0)
		assertEqual(t, "Total", page.Total, 0)
		assertEqual(t, "HasNext", page.HasNext(), false)

		var nilPage *mfnav.DateNAVPage
		assertEqual(t, "nil DateNAVPage.HasNext", nilPage.HasNext(), false)
	})
}

func TestDatesNAVs_BuilderImmutability(t *testing.T) {
	t.Parallel()

	var seen []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery)
		writeJSON(t, w, http.StatusOK, `{"nav_date":"2026-12-22","data":[],"total":0,"page":1,"page_size":250}`)
	})

	base := client.Dates.NAVs()
	dated := base.Date("2026-12-21")
	paged := base.Page(2).PageSize(50)

	if _, err := base.Do(t.Context()); err != nil {
		t.Fatalf("base.Do() unexpected error: %v", err)
	}
	if _, err := dated.Do(t.Context()); err != nil {
		t.Fatalf("dated.Do() unexpected error: %v", err)
	}
	if _, err := paged.Do(t.Context()); err != nil {
		t.Fatalf("paged.Do() unexpected error: %v", err)
	}

	want := []string{
		"/api/date?page=1&page_size=250",
		"/api/date/2026-12-21?page=1&page_size=250",
		"/api/date?page=2&page_size=50",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("observed requests = %v, want %v", seen, want)
	}
}

func TestDatesNAVs_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilSvc *mfnav.DatesService
	var zero mfnav.RequestDatesNAVs

	tests := []struct {
		name string
		call func() error
	}{
		{name: "zero_value", call: func() error { _, err := zero.Do(t.Context()); return err }},
		{name: "nil_service", call: func() error { _, err := nilSvc.NAVs().Do(t.Context()); return err }},
		{name: "nil_context", call: func() error { _, err := client.Dates.NAVs().Do(nilCtx); return err }},
		{name: "empty_date", call: func() error { _, err := client.Dates.NAVs().Date("").Do(t.Context()); return err }},
		{name: "whitespace_date", call: func() error { _, err := client.Dates.NAVs().Date("   ").Do(t.Context()); return err }},
		{name: "non_padded_date", call: func() error { _, err := client.Dates.NAVs().Date("2026-1-5").Do(t.Context()); return err }},
		{name: "invalid_calendar_date", call: func() error { _, err := client.Dates.NAVs().Date("2026-02-30").Do(t.Context()); return err }},
		{name: "reversed_date_format", call: func() error { _, err := client.Dates.NAVs().Date("22-12-2026").Do(t.Context()); return err }},
		{name: "page_zero", call: func() error { _, err := client.Dates.NAVs().Page(0).Do(t.Context()); return err }},
		{name: "page_above_max", call: func() error { _, err := client.Dates.NAVs().Page(1_000_001).Do(t.Context()); return err }},
		{name: "page_size_zero", call: func() error { _, err := client.Dates.NAVs().PageSize(0).Do(t.Context()); return err }},
		{name: "page_size_above_max", call: func() error { _, err := client.Dates.NAVs().PageSize(10_001).Do(t.Context()); return err }},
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

func TestDatesNAVs_IterAndAll(t *testing.T) {
	t.Parallel()

	t.Run("iter_upgrades_unset_page_size_to_10000", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("page") {
			case "2":
				assertRequest(t, r, "/api/date/2026-12-22", map[string]string{
					"page":      "2",
					"page_size": "10000",
				})
				writeJSON(t, w, http.StatusOK, `{"nav_date":"2026-12-22","data":[{"scheme_code":201,"nav":12.5}],"total":10002,"page":2,"page_size":10000}`)
			case "3":
				assertRequest(t, r, "/api/date/2026-12-22", map[string]string{
					"page":      "3",
					"page_size": "10000",
				})
				writeJSON(t, w, http.StatusOK, `{"nav_date":"2026-12-22","data":[{"scheme_code":301,"nav":15.0}],"total":10002,"page":3,"page_size":10000}`)
			default:
				t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		})

		var codes []int
		for item, err := range client.Dates.NAVs().Date("2026-12-22").Page(2).Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() unexpected error: %v", err)
			}
			codes = append(codes, item.SchemeCode)
		}
		if !slices.Equal(codes, []int{201, 301}) {
			t.Errorf("Iter() codes = %v, want [201 301]", codes)
		}
	})

	t.Run("iter_explicit_page_size_and_early_break", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			assertRequest(t, r, "/api/date", map[string]string{
				"page":      "1",
				"page_size": "2",
			})
			writeJSON(t, w, http.StatusOK, `{"nav_date":"2026-12-22","data":[{"scheme_code":1,"nav":10},{"scheme_code":2,"nav":20}],"total":5,"page":1,"page_size":2}`)
		})

		var codes []int
		for item, err := range client.Dates.NAVs().PageSize(2).Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() unexpected error: %v", err)
			}
			codes = append(codes, item.SchemeCode)
			break
		}
		if !slices.Equal(codes, []int{1}) {
			t.Errorf("codes = %v, want [1]", codes)
		}
		assertEqual(t, "HTTP calls", calls.Load(), int32(1))
	})

	t.Run("all_overrides_page_and_page_size", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("page") {
			case "1":
				assertRequest(t, r, "/api/date", map[string]string{
					"page":      "1",
					"page_size": "10000",
				})
				writeJSON(t, w, http.StatusOK, `{"nav_date":"2026-12-22","data":[{"scheme_code":10,"nav":10},{"scheme_code":20,"nav":20}],"total":10001,"page":1,"page_size":10000}`)
			case "2":
				assertRequest(t, r, "/api/date", map[string]string{
					"page":      "2",
					"page_size": "10000",
				})
				writeJSON(t, w, http.StatusOK, `{"nav_date":"2026-12-22","data":[{"scheme_code":30,"nav":30}],"total":10001,"page":2,"page_size":10000}`)
			default:
				t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		})

		got, err := client.Dates.NAVs().Page(5).PageSize(2).All(t.Context())
		if err != nil {
			t.Fatalf("All() unexpected error: %v", err)
		}
		codes := make([]int, len(got))
		for i, item := range got {
			codes[i] = item.SchemeCode
		}
		if !slices.Equal(codes, []int{10, 20, 30}) {
			t.Errorf("All() codes = %v, want [10 20 30]", codes)
		}
	})

	t.Run("all_discards_partial_results_on_page_2_error", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" {
				writeJSON(t, w, http.StatusOK, `{"nav_date":"2026-12-22","data":[{"scheme_code":10,"nav":10}],"total":10001,"page":1,"page_size":10000}`)
				return
			}
			writeJSON(t, w, http.StatusUnprocessableEntity, `{"detail":[{"loc":["query","page"],"msg":"bad"}]}`)
		})

		got, err := client.Dates.NAVs().All(t.Context())
		assertAPIError(t, err, http.StatusUnprocessableEntity, mfnav.ErrUnprocessableContent)
		if got != nil {
			t.Errorf("All() slice on error = %v, want nil", got)
		}
	})
}
