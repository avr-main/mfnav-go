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

	"github.com/avr-main/mfnav-go"
)

func TestFundsSearch_Do(t *testing.T) {
	t.Parallel()

	t.Run("default_params_and_decoding", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/funds/search", map[string]string{
				"page":      "1",
				"page_size": "250",
			})
			writeJSON(t, w, http.StatusOK, `{
				"results": [
					{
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
					{
						"scheme_code": 100642,
						"scheme_name": "OTHER FUND",
						"fund_house": "Other AMC",
						"plan_type": "Unknown",
						"option_type": "Other",
						"isin": null,
						"isin_reinvest": null,
						"category": "Other Scheme",
						"sub_category": null
					}
				],
				"total": 2,
				"page": 1,
				"page_size": 250
			}`)
		})

		page, err := client.Funds.Search().Do(t.Context())
		if err != nil {
			t.Fatalf("Funds.Search().Do() unexpected error: %v", err)
		}
		assertEqual(t, "Total", page.Total, 2)
		assertEqual(t, "HasNext", page.HasNext(), false)
		if len(page.Results) != 2 {
			t.Fatalf("len(Results) = %d, want 2", len(page.Results))
		}
		assertEqual(t, "Results[0].SchemeCode", page.Results[0].SchemeCode, 100641)
		assertPtrEqual(t, "Results[0].ISIN", page.Results[0].ISIN, "INF200K01LJ4")
		assertPtrNil(t, "Results[0].ISINReinvest", page.Results[0].ISINReinvest)
		assertPtrEqual(t, "Results[0].SubCategory", page.Results[0].SubCategory, "Ultra Short Term Fund")

		assertPtrNil(t, "Results[1].ISIN", page.Results[1].ISIN)
		assertPtrNil(t, "Results[1].SubCategory", page.Results[1].SubCategory)
	})

	t.Run("trimmed_filters_and_utf8_bounds", func(t *testing.T) {
		t.Parallel()
		maxQuery := strings.Repeat("₹", 200)
		maxCategory := strings.Repeat("₹", 80)
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/funds/search", map[string]string{
				"q":         maxQuery,
				"category":  maxCategory,
				"page":      "2",
				"page_size": "500",
			})
			writeJSON(t, w, http.StatusOK, `{"results":[],"total":0,"page":2,"page_size":500}`)
		})

		_, err := client.Funds.Search().
			Query(" " + maxQuery + " ").
			Category(" " + maxCategory + " ").
			Page(2).
			PageSize(500).
			Do(t.Context())
		if err != nil {
			t.Fatalf("Funds.Search() max UTF-8 bounds unexpected error: %v", err)
		}
	})
}

func TestFundsSearch_BuilderImmutability(t *testing.T) {
	t.Parallel()

	var seen []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RawQuery)
		writeJSON(t, w, http.StatusOK, `{"results":[],"total":0,"page":1,"page_size":250}`)
	})

	base := client.Funds.Search().Query("sbi")
	withCat := base.Category("Debt Scheme")
	paged := base.Page(2).PageSize(10)

	if _, err := base.Do(t.Context()); err != nil {
		t.Fatalf("base.Do() unexpected error: %v", err)
	}
	if _, err := withCat.Do(t.Context()); err != nil {
		t.Fatalf("withCat.Do() unexpected error: %v", err)
	}
	if _, err := paged.Do(t.Context()); err != nil {
		t.Fatalf("paged.Do() unexpected error: %v", err)
	}

	want := []string{
		"page=1&page_size=250&q=sbi",
		"category=Debt+Scheme&page=1&page_size=250&q=sbi",
		"page=2&page_size=10&q=sbi",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("observed queries = %v, want %v", seen, want)
	}
}

func TestFundsSearch_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilSvc *mfnav.FundsService
	var zero mfnav.RequestFundsSearch

	tests := []struct {
		name string
		call func() error
	}{
		{name: "zero_value", call: func() error { _, err := zero.Do(t.Context()); return err }},
		{name: "nil_service", call: func() error { _, err := nilSvc.Search().Do(t.Context()); return err }},
		{name: "nil_context", call: func() error { _, err := client.Funds.Search().Do(nilCtx); return err }},
		{name: "empty_query", call: func() error { _, err := client.Funds.Search().Query("").Do(t.Context()); return err }},
		{name: "whitespace_query", call: func() error { _, err := client.Funds.Search().Query("   ").Do(t.Context()); return err }},
		{name: "short_query", call: func() error { _, err := client.Funds.Search().Query("a").Do(t.Context()); return err }},
		{name: "long_query", call: func() error {
			_, err := client.Funds.Search().Query(strings.Repeat("a", 201)).Do(t.Context())
			return err
		}},
		{name: "empty_category", call: func() error { _, err := client.Funds.Search().Category("").Do(t.Context()); return err }},
		{name: "whitespace_category", call: func() error { _, err := client.Funds.Search().Category("   ").Do(t.Context()); return err }},
		{name: "long_category", call: func() error {
			_, err := client.Funds.Search().Category(strings.Repeat("c", 81)).Do(t.Context())
			return err
		}},
		{name: "page_zero", call: func() error { _, err := client.Funds.Search().Page(0).Do(t.Context()); return err }},
		{name: "page_above_max", call: func() error { _, err := client.Funds.Search().Page(1_000_001).Do(t.Context()); return err }},
		{name: "page_size_zero", call: func() error { _, err := client.Funds.Search().PageSize(0).Do(t.Context()); return err }},
		{name: "page_size_above_max", call: func() error { _, err := client.Funds.Search().PageSize(501).Do(t.Context()); return err }},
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

func TestFundsSearch_IterAndAll(t *testing.T) {
	t.Parallel()

	t.Run("iter_upgrades_unset_page_size_to_500", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("page") {
			case "1":
				assertRequest(t, r, "/api/funds/search", map[string]string{
					"q":         "sbi",
					"page":      "1",
					"page_size": "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":101}],"total":501,"page":1,"page_size":500}`)
			case "2":
				assertRequest(t, r, "/api/funds/search", map[string]string{
					"q":         "sbi",
					"page":      "2",
					"page_size": "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":102}],"total":501,"page":2,"page_size":500}`)
			default:
				t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		})

		var codes []int
		for item, err := range client.Funds.Search().Query("sbi").Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() unexpected error: %v", err)
			}
			codes = append(codes, item.SchemeCode)
		}
		if !slices.Equal(codes, []int{101, 102}) {
			t.Errorf("Iter() codes = %v, want [101 102]", codes)
		}
	})

	t.Run("iter_explicit_page_size_and_early_break", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			assertRequest(t, r, "/api/funds/search", map[string]string{
				"page":      "1",
				"page_size": "2",
			})
			writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":1},{"scheme_code":2}],"total":5,"page":1,"page_size":2}`)
		})

		for _, err := range client.Funds.Search().PageSize(2).Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() unexpected error: %v", err)
			}
			break
		}
		assertEqual(t, "HTTP calls", calls.Load(), int32(1))
	})

	t.Run("all_overrides_page_and_page_size", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/funds/search", map[string]string{
				"category":  "Debt Scheme",
				"page":      "1",
				"page_size": "500",
			})
			writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":11},{"scheme_code":12}],"total":2,"page":1,"page_size":500}`)
		})

		got, err := client.Funds.Search().Category("Debt Scheme").Page(4).PageSize(2).All(t.Context())
		if err != nil {
			t.Fatalf("All() unexpected error: %v", err)
		}
		assertEqual(t, "len(got)", len(got), 2)
	})
}

func TestFundsGet_DoPopulatedNullAndOmitted(t *testing.T) {
	t.Parallel()

	t.Run("populated_with_daily_and_category_metrics_and_omitted_keys", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/funds/100641", nil)
			writeJSON(t, w, http.StatusOK, `{
				"scheme_code": 100641,
				"scheme_name": "SBI ULTRA SHORT TERM FUND - REGULAR PLAN - GROWTH",
				"fund_house": "SBI Mutual Fund",
				"plan_type": "Regular",
				"option_type": "Growth",
				"isin": "INF200K01LJ4",
				"isin_reinvest": null,
				"category": "Debt Scheme",
				"sub_category": "Ultra Short Term Fund",
				"fund_house_slug": "sbi-mutual-fund",
				"category_slug": "debt-scheme-ultra-short-term-fund",
				"latest_nav_date": "2026-12-22",
				"latest_nav": 6530.9969,
				"latest_day_change_pct": -0.0037,
				"earliest_nav_date": "2006-04-01",
				"scheme_launch_date": "2006-03-15",
				"scheme_nfo_closed_date": "2006-03-31",
				"fund_structure": "Open Ended",
				"aum_period": "Oct - Dec 2026",
				"aum_period_end": "2026-12-31",
				"average_aum_lakhs": 1543210.5,
				"daily_metrics": {
					"as_of_date": "2026-12-22",
					"methodology_version": "1.0",
					"cagr_1y": 0.0712,
					"cagr_inception": 0.0745,
					"cagr_inception_under_1y": false,
					"abs_return_1y": 0.0712,
					"abs_return_inception": 414.47,
					"max_dd_1y": -0.0012,
					"dd_duration_1y": 5,
					"vol_1y": 0.0041,
					"downside_dev_1y": 0.0019,
					"sharpe_1y": 1.85,
					"sortino_1y": 3.12,
					"calmar_1y": 59.33,
					"var_95_1y": 0.0,
					"cvar_95_1y": -0.0005,
					"skewness_1y": -0.15,
					"kurtosis_1y": 2.4
				},
				"category_metrics": {
					"category": "Debt Scheme",
					"sub_category": "Ultra Short Term Fund",
					"plan_type": "Regular",
					"as_of_date": "2026-12-22",
					"n_funds": 28,
					"metrics": {
						"cagr_1y": {"n": 28, "mean": 0.068, "median": 0.069, "enough": true},
						"abs_return_3y": {"n": 25, "mean": 0.21, "median": 0.22, "enough": true},
						"max_dd_5y": {"n": 20, "mean": -0.02, "median": -0.015, "enough": true},
						"vol_7y": {"n": 18, "mean": 0.01, "median": 0.009, "enough": true},
						"downside_dev_10y": {"n": 12, "mean": 0.005, "median": 0.004, "enough": true},
						"sharpe_1y": {"n": 28, "mean": 1.4, "median": 1.5, "enough": true},
						"sortino_3y": {"n": 25, "mean": 2.1, "median": 2.2, "enough": true},
						"calmar_5y": {"n": 8, "mean": 4.5, "median": 4.2, "enough": false}
					}
				},
				"last_updated": "2026-12-22 23:15:00 IST",
				"source": "AMFI"
			}`)
		})

		got, err := client.Funds.Get("100641").Do(t.Context())
		if err != nil {
			t.Fatalf("Funds.Get().Do() unexpected error: %v", err)
		}
		assertEqual(t, "SchemeCode", got.SchemeCode, 100641)
		assertEqual(t, "FundHouseSlug", got.FundHouseSlug, "sbi-mutual-fund")
		assertEqual(t, "CategorySlug", got.CategorySlug, "debt-scheme-ultra-short-term-fund")
		assertPtrEqual(t, "LatestNAV", got.LatestNAV, 6530.9969)
		assertPtrEqual(t, "LatestDayChangePct", got.LatestDayChangePct, -0.0037)
		assertPtrEqual(t, "EarliestNAVDate", got.EarliestNAVDate, "2006-04-01")
		assertPtrEqual(t, "SchemeLaunchDate", got.SchemeLaunchDate, "2006-03-15")
		assertPtrEqual(t, "SchemeNFOClosedDate", got.SchemeNFOClosedDate, "2006-03-31")
		assertPtrEqual(t, "FundStructure", got.FundStructure, "Open Ended")
		assertPtrEqual(t, "AUMPeriod", got.AUMPeriod, "Oct - Dec 2026")
		assertPtrEqual(t, "AUMPeriodEnd", got.AUMPeriodEnd, "2026-12-31")
		assertPtrEqual(t, "AverageAUMLakhs", got.AverageAUMLakhs, 1543210.5)
		assertEqual(t, "LastUpdated", got.LastUpdated, "2026-12-22 23:15:00 IST")
		assertEqual(t, "Source", got.Source, "AMFI")

		if got.DailyMetrics == nil {
			t.Fatal("DailyMetrics = nil, want non-nil")
		}
		dm := got.DailyMetrics
		assertEqual(t, "DailyMetrics.AsOfDate", dm.AsOfDate, "2026-12-22")
		assertEqual(t, "DailyMetrics.MethodologyVersion", dm.MethodologyVersion, "1.0")
		assertPtrEqual(t, "CAGR1Y", dm.CAGR1Y, 0.0712)
		assertPtrNil(t, "CAGR10Y omitted", dm.CAGR10Y)
		assertPtrEqual(t, "CAGRInception", dm.CAGRInception, 0.0745)
		assertPtrEqual(t, "CAGRInceptionUnder1Y", dm.CAGRInceptionUnder1Y, false)
		assertPtrEqual(t, "AbsReturn1Y", dm.AbsReturn1Y, 0.0712)
		assertPtrEqual(t, "AbsReturnInception", dm.AbsReturnInception, 414.47)
		assertPtrEqual(t, "MaxDD1Y", dm.MaxDD1Y, -0.0012)
		assertPtrEqual(t, "DDDuration1Y", dm.DDDuration1Y, 5)
		assertPtrEqual(t, "Vol1Y", dm.Vol1Y, 0.0041)
		assertPtrEqual(t, "DownsideDev1Y", dm.DownsideDev1Y, 0.0019)
		assertPtrEqual(t, "Sharpe1Y", dm.Sharpe1Y, 1.85)
		assertPtrEqual(t, "Sortino1Y", dm.Sortino1Y, 3.12)
		assertPtrEqual(t, "Calmar1Y", dm.Calmar1Y, 59.33)
		assertPtrEqual(t, "VaR95Pct1Y zero distinct from omitted", dm.VaR95Pct1Y, 0.0)
		assertPtrNil(t, "VaR95Pct10Y omitted", dm.VaR95Pct10Y)
		assertPtrEqual(t, "CVaR95Pct1Y", dm.CVaR95Pct1Y, -0.0005)
		assertPtrEqual(t, "Skewness1Y", dm.Skewness1Y, -0.15)
		assertPtrEqual(t, "Kurtosis1Y", dm.Kurtosis1Y, 2.4)

		if got.CategoryMetrics == nil {
			t.Fatal("CategoryMetrics = nil, want non-nil")
		}
		cm := got.CategoryMetrics
		assertEqual(t, "CategoryMetrics.NFunds", cm.NFunds, 28)
		assertPtrEqual(t, "CategoryMetrics.SubCategory", cm.SubCategory, "Ultra Short Term Fund")
		if cm.Metrics.CAGR1Y == nil {
			t.Fatal("CategoryMetrics.Metrics.CAGR1Y = nil, want non-nil")
		}
		assertEqual(t, "Metrics.CAGR1Y.N", cm.Metrics.CAGR1Y.N, 28)
		assertEqual(t, "Metrics.CAGR1Y.Mean", cm.Metrics.CAGR1Y.Mean, 0.068)
		assertEqual(t, "Metrics.CAGR1Y.Median", cm.Metrics.CAGR1Y.Median, 0.069)
		assertEqual(t, "Metrics.CAGR1Y.Enough", cm.Metrics.CAGR1Y.Enough, true)
		if cm.Metrics.Calmar5Y == nil {
			t.Fatal("CategoryMetrics.Metrics.Calmar5Y = nil, want non-nil")
		}
		assertEqual(t, "Metrics.Calmar5Y.Enough", cm.Metrics.Calmar5Y.Enough, false)
		assertPtrNil(t, "Metrics.CAGR10Y omitted", cm.Metrics.CAGR10Y)
		if cm.Metrics.AbsReturn3Y == nil || cm.Metrics.MaxDD5Y == nil || cm.Metrics.Vol7Y == nil ||
			cm.Metrics.DownsideDev10Y == nil || cm.Metrics.Sharpe1Y == nil || cm.Metrics.Sortino3Y == nil {
			t.Error("one or more populated CategoryMetricStats fields decoded as nil")
		}
	})

	t.Run("isin_lookup_and_null_optional_sections", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/funds/INF200K01LJ4", nil)
			writeJSON(t, w, http.StatusOK, `{
				"scheme_code": 100641,
				"scheme_name": "SPARSE SCHEME",
				"fund_house": "SBI Mutual Fund",
				"plan_type": "Direct",
				"option_type": "Growth",
				"isin": "INF200K01LJ4",
				"isin_reinvest": null,
				"category": "Other Scheme",
				"sub_category": null,
				"fund_house_slug": "sbi-mutual-fund",
				"category_slug": "other-scheme",
				"latest_nav_date": null,
				"latest_nav": null,
				"latest_day_change_pct": null,
				"earliest_nav_date": null,
				"scheme_launch_date": null,
				"scheme_nfo_closed_date": null,
				"fund_structure": null,
				"aum_period": null,
				"aum_period_end": null,
				"average_aum_lakhs": null,
				"daily_metrics": null,
				"category_metrics": null,
				"last_updated": "2026-12-22 23:15:00 IST",
				"source": "AMFI"
			}`)
		})

		got, err := client.Funds.Get(" INF200K01LJ4 ").Do(t.Context())
		if err != nil {
			t.Fatalf("Funds.Get(ISIN).Do() unexpected error: %v", err)
		}
		assertPtrNil(t, "LatestNAV", got.LatestNAV)
		assertPtrNil(t, "AverageAUMLakhs", got.AverageAUMLakhs)
		assertPtrNil(t, "DailyMetrics", got.DailyMetrics)
		assertPtrNil(t, "CategoryMetrics", got.CategoryMetrics)
	})
}

func TestFundsGet_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilSvc *mfnav.FundsService
	var zero mfnav.RequestFundsGet

	tests := []struct {
		name string
		call func() error
	}{
		{name: "zero_value", call: func() error { _, err := zero.Do(t.Context()); return err }},
		{name: "nil_service", call: func() error { _, err := nilSvc.Get("100641").Do(t.Context()); return err }},
		{name: "nil_context", call: func() error { _, err := client.Funds.Get("100641").Do(nilCtx); return err }},
		{name: "empty_id", call: func() error { _, err := client.Funds.Get("").Do(t.Context()); return err }},
		{name: "whitespace_id", call: func() error { _, err := client.Funds.Get("   ").Do(t.Context()); return err }},
		{name: "dot_segment", call: func() error { _, err := client.Funds.Get(".").Do(t.Context()); return err }},
		{name: "dotdot_segment", call: func() error { _, err := client.Funds.Get("..").Do(t.Context()); return err }},
		{name: "zero_code", call: func() error { _, err := client.Funds.Get("0").Do(t.Context()); return err }},
		{name: "negative_code", call: func() error { _, err := client.Funds.Get("-100641").Do(t.Context()); return err }},
		{name: "negative_overflow", call: func() error { _, err := client.Funds.Get("-99999999999999999999999").Do(t.Context()); return err }},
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

func TestFundsGet_HTTPErrors(t *testing.T) {
	t.Parallel()

	t.Run("conflict_ambiguous_isin", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusConflict, `{
				"detail": {
					"message": "Multiple schemes match ISIN",
					"candidates": [100641, 100642]
				}
			}`)
		})

		_, err := client.Funds.Get("INF200K01LJ4").Do(t.Context())
		apiErr := assertAPIError(t, err, http.StatusConflict, mfnav.ErrConflict)

		var detail struct {
			Message    string `json:"message"`
			Candidates []int  `json:"candidates"`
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
		_, err := client.Funds.Get("999999").Do(t.Context())
		assertAPIError(t, err, http.StatusNotFound, mfnav.ErrNotFound)
	})

	t.Run("unprocessable_content", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusUnprocessableEntity, `{"detail":[{"loc":["path","id"],"msg":"invalid"}]}`)
		})
		_, err := client.Funds.Get("BADISIN").Do(t.Context())
		assertAPIError(t, err, http.StatusUnprocessableEntity, mfnav.ErrUnprocessableContent)
	})
}

func TestFundsPlan_Do(t *testing.T) {
	t.Parallel()

	t.Run("plan_only_case_insensitive", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/funds/direct", map[string]string{
				"page":      "1",
				"page_size": "250",
			})
			writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":101,"plan_type":"Direct","option_type":"Growth"}],"total":1,"page":1,"page_size":250}`)
		})

		page, err := client.Funds.Plan(" DIRECT ").Do(t.Context())
		if err != nil {
			t.Fatalf("Funds.Plan().Do() unexpected error: %v", err)
		}
		assertEqual(t, "len(Results)", len(page.Results), 1)
		assertEqual(t, "Results[0].SchemeCode", page.Results[0].SchemeCode, 101)
	})

	t.Run("plan_and_option_case_insensitive", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/funds/regular/idcw", map[string]string{
				"page":      "2",
				"page_size": "100",
			})
			writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":202,"plan_type":"Regular","option_type":"IDCW"}],"total":101,"page":2,"page_size":100}`)
		})

		page, err := client.Funds.Plan("Regular").Option(" IDCW ").Page(2).PageSize(100).Do(t.Context())
		if err != nil {
			t.Fatalf("Funds.Plan().Option().Do() unexpected error: %v", err)
		}
		assertEqual(t, "Results[0].SchemeCode", page.Results[0].SchemeCode, 202)
		assertEqual(t, "HasNext", page.HasNext(), false)
	})
}

func TestFundsPlan_BuilderImmutability(t *testing.T) {
	t.Parallel()

	var seen []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery)
		writeJSON(t, w, http.StatusOK, `{"results":[],"total":0,"page":1,"page_size":250}`)
	})

	base := client.Funds.Plan("direct")
	growth := base.Option("growth")
	paged := base.Page(3).PageSize(25)

	if _, err := base.Do(t.Context()); err != nil {
		t.Fatalf("base.Do() unexpected error: %v", err)
	}
	if _, err := growth.Do(t.Context()); err != nil {
		t.Fatalf("growth.Do() unexpected error: %v", err)
	}
	if _, err := paged.Do(t.Context()); err != nil {
		t.Fatalf("paged.Do() unexpected error: %v", err)
	}

	want := []string{
		"/api/funds/direct?page=1&page_size=250",
		"/api/funds/direct/growth?page=1&page_size=250",
		"/api/funds/direct?page=3&page_size=25",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("observed requests = %v, want %v", seen, want)
	}
}

func TestFundsPlan_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilSvc *mfnav.FundsService
	var zero mfnav.RequestFundsPlan

	tests := []struct {
		name string
		call func() error
	}{
		{name: "zero_value", call: func() error { _, err := zero.Do(t.Context()); return err }},
		{name: "nil_service", call: func() error { _, err := nilSvc.Plan("direct").Do(t.Context()); return err }},
		{name: "nil_context", call: func() error { _, err := client.Funds.Plan("direct").Do(nilCtx); return err }},
		{name: "empty_plan", call: func() error { _, err := client.Funds.Plan("").Do(t.Context()); return err }},
		{name: "invalid_plan", call: func() error { _, err := client.Funds.Plan("institutional").Do(t.Context()); return err }},
		{name: "empty_option", call: func() error { _, err := client.Funds.Plan("direct").Option("").Do(t.Context()); return err }},
		{name: "invalid_option", call: func() error { _, err := client.Funds.Plan("direct").Option("dividend").Do(t.Context()); return err }},
		{name: "page_zero", call: func() error { _, err := client.Funds.Plan("direct").Page(0).Do(t.Context()); return err }},
		{name: "page_above_max", call: func() error { _, err := client.Funds.Plan("direct").Page(1_000_001).Do(t.Context()); return err }},
		{name: "page_size_zero", call: func() error { _, err := client.Funds.Plan("direct").PageSize(0).Do(t.Context()); return err }},
		{name: "page_size_above_max", call: func() error { _, err := client.Funds.Plan("direct").PageSize(501).Do(t.Context()); return err }},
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

func TestFundsPlan_IterAndAll(t *testing.T) {
	t.Parallel()

	t.Run("iter_upgrades_unset_page_size_to_500", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("page") {
			case "1":
				assertRequest(t, r, "/api/funds/direct/growth", map[string]string{
					"page":      "1",
					"page_size": "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":1}],"total":501,"page":1,"page_size":500}`)
			case "2":
				assertRequest(t, r, "/api/funds/direct/growth", map[string]string{
					"page":      "2",
					"page_size": "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":2}],"total":501,"page":2,"page_size":500}`)
			default:
				t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		})

		var codes []int
		for item, err := range client.Funds.Plan("direct").Option("growth").Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() unexpected error: %v", err)
			}
			codes = append(codes, item.SchemeCode)
		}
		if !slices.Equal(codes, []int{1, 2}) {
			t.Errorf("Iter() codes = %v, want [1 2]", codes)
		}
	})

	t.Run("all_overrides_page_and_page_size_and_errors_cleanly", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" {
				assertRequest(t, r, "/api/funds/regular", map[string]string{
					"page":      "1",
					"page_size": "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":10}],"total":501,"page":1,"page_size":500}`)
				return
			}
			writeJSON(t, w, http.StatusInternalServerError, `{"detail":"server fail"}`)
		})

		got, err := client.Funds.Plan("regular").Page(3).PageSize(5).All(t.Context())
		assertAPIError(t, err, http.StatusInternalServerError, mfnav.ErrServer)
		if got != nil {
			t.Errorf("All() slice on error = %v, want nil", got)
		}
	})
}
