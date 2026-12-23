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

func TestCategoriesList_DoAndIter(t *testing.T) {
	t.Parallel()

	const listJSON = `{
		"results": [
			{
				"id": 1,
				"category": "Equity Scheme",
				"sub_category": "Large Cap Fund",
				"slug": "equity-scheme-large-cap-fund",
				"scheme_count": 120,
				"active_scheme_count": 98
			},
			{
				"id": 2,
				"category": "Other Scheme",
				"sub_category": null,
				"slug": "other-scheme",
				"scheme_count": 40,
				"active_scheme_count": 15
			}
		]
	}`

	t.Run("do_decodes_populated_and_null_fields", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/categories/", nil)
			writeJSON(t, w, http.StatusOK, listJSON)
		})

		got, err := client.Categories.List().Do(t.Context())
		if err != nil {
			t.Fatalf("Categories.List().Do() unexpected error: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("len(got) = %d, want 2", len(got))
		}
		assertEqual(t, "got[0].ID", got[0].ID, 1)
		assertEqual(t, "got[0].Category", got[0].Category, "Equity Scheme")
		assertPtrEqual(t, "got[0].SubCategory", got[0].SubCategory, "Large Cap Fund")
		assertEqual(t, "got[0].Slug", got[0].Slug, "equity-scheme-large-cap-fund")
		assertEqual(t, "got[0].SchemeCount", got[0].SchemeCount, 120)
		assertEqual(t, "got[0].ActiveSchemeCount", got[0].ActiveSchemeCount, 98)

		assertEqual(t, "got[1].ID", got[1].ID, 2)
		assertPtrNil(t, "got[1].SubCategory", got[1].SubCategory)
	})

	t.Run("iter_full_and_early_break", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/categories/", nil)
			writeJSON(t, w, http.StatusOK, listJSON)
		})

		var ids []int
		for item, err := range client.Categories.List().Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() unexpected error: %v", err)
			}
			ids = append(ids, item.ID)
		}
		if !slices.Equal(ids, []int{1, 2}) {
			t.Errorf("Iter() IDs = %v, want [1 2]", ids)
		}

		var firstOnly []int
		for item, err := range client.Categories.List().Iter(t.Context()) {
			if err != nil {
				t.Fatalf("Iter() early break unexpected error: %v", err)
			}
			firstOnly = append(firstOnly, item.ID)
			break
		}
		if !slices.Equal(firstOnly, []int{1}) {
			t.Errorf("Iter() early break IDs = %v, want [1]", firstOnly)
		}
	})

	t.Run("iter_api_error", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusInternalServerError, `{"detail":"boom"}`)
		})

		count := 0
		for item, err := range client.Categories.List().Iter(t.Context()) {
			count++
			assertEqual(t, "zero item ID on error", item.ID, 0)
			assertAPIError(t, err, http.StatusInternalServerError, mfnav.ErrServer)
		}
		assertEqual(t, "error yield count", count, 1)
	})
}

func TestCategoriesList_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilSvc *mfnav.CategoriesService
	var zero mfnav.RequestCategoriesList

	for _, tc := range []struct {
		name string
		call func() error
	}{
		{
			name: "zero_value_do",
			call: func() error {
				_, err := zero.Do(t.Context())
				return err
			},
		},
		{
			name: "nil_service_do",
			call: func() error {
				_, err := nilSvc.List().Do(t.Context())
				return err
			},
		},
		{
			name: "nil_context_do",
			call: func() error {
				_, err := client.Categories.List().Do(nilCtx)
				return err
			},
		},
		{
			name: "zero_value_iter",
			call: func() error {
				for _, err := range zero.Iter(t.Context()) {
					return err
				}
				return nil
			},
		},
		{
			name: "nil_context_iter",
			call: func() error {
				for _, err := range client.Categories.List().Iter(nilCtx) {
					return err
				}
				return nil
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := tc.call(); !errors.Is(err, mfnav.ErrInvalidArgument) {
				t.Errorf("%s err = %v, want ErrInvalidArgument", tc.name, err)
			}
		})
	}
}

func TestCategoriesFunds_DoDecoding(t *testing.T) {
	t.Parallel()

	t.Run("default_params_and_full_decoding", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/categories/12/funds", map[string]string{
				"active_only": "false",
				"page":        "1",
				"page_size":   "250",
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
						"isin_reinvest": "INF200K01LK2",
						"category": "Debt Scheme",
						"sub_category": "Ultra Short Term Fund",
						"latest_nav_date": "2026-12-22",
						"latest_nav": 6530.9969,
						"is_dormant": false
					},
					{
						"scheme_code": 100642,
						"scheme_name": "OLD DORMANT SCHEME",
						"fund_house": "Legacy AMC",
						"plan_type": "Unknown",
						"option_type": "Other",
						"isin": null,
						"isin_reinvest": null,
						"category": "Debt Scheme",
						"sub_category": null,
						"latest_nav_date": null,
						"latest_nav": null,
						"is_dormant": true
					}
				],
				"total": 5,
				"page": 1,
				"page_size": 250
			}`)
		})

		page, err := client.Categories.Funds(" 12 ").Do(t.Context())
		if err != nil {
			t.Fatalf("Categories.Funds().Do() unexpected error: %v", err)
		}
		assertEqual(t, "Total", page.Total, 5)
		assertEqual(t, "Page", page.Page, 1)
		assertEqual(t, "PageSize", page.PageSize, 250)
		assertEqual(t, "HasNext", page.HasNext(), true)
		if len(page.Results) != 2 {
			t.Fatalf("len(Results) = %d, want 2", len(page.Results))
		}

		active := page.Results[0]
		assertEqual(t, "active.SchemeCode", active.SchemeCode, 100641)
		assertEqual(t, "active.SchemeName", active.SchemeName, "SBI ULTRA SHORT TERM FUND - REGULAR PLAN - GROWTH")
		assertEqual(t, "active.FundHouse", active.FundHouse, "SBI Mutual Fund")
		assertEqual(t, "active.PlanType", active.PlanType, "Regular")
		assertEqual(t, "active.OptionType", active.OptionType, "Growth")
		assertPtrEqual(t, "active.ISIN", active.ISIN, "INF200K01LJ4")
		assertPtrEqual(t, "active.ISINReinvest", active.ISINReinvest, "INF200K01LK2")
		assertEqual(t, "active.Category", active.Category, "Debt Scheme")
		assertPtrEqual(t, "active.SubCategory", active.SubCategory, "Ultra Short Term Fund")
		assertPtrEqual(t, "active.LatestNAVDate", active.LatestNAVDate, "2026-12-22")
		assertPtrEqual(t, "active.LatestNAV", active.LatestNAV, 6530.9969)
		assertEqual(t, "active.IsDormant", active.IsDormant, false)

		dormant := page.Results[1]
		assertEqual(t, "dormant.SchemeCode", dormant.SchemeCode, 100642)
		assertPtrNil(t, "dormant.ISIN", dormant.ISIN)
		assertPtrNil(t, "dormant.ISINReinvest", dormant.ISINReinvest)
		assertPtrNil(t, "dormant.SubCategory", dormant.SubCategory)
		assertPtrNil(t, "dormant.LatestNAVDate", dormant.LatestNAVDate)
		assertPtrNil(t, "dormant.LatestNAV", dormant.LatestNAV)
		assertEqual(t, "dormant.IsDormant", dormant.IsDormant, true)
	})

	t.Run("slug_with_active_only_and_custom_pagination", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assertRequest(t, r, "/api/categories/equity-large-cap/funds", map[string]string{
				"active_only": "true",
				"page":        "2",
				"page_size":   "500",
			})
			writeJSON(t, w, http.StatusOK, `{"results":[],"total":0,"page":2,"page_size":500}`)
		})

		page, err := client.Categories.Funds("equity-large-cap").ActiveOnly(true).Page(2).PageSize(500).Do(t.Context())
		if err != nil {
			t.Fatalf("Categories.Funds().Do() unexpected error: %v", err)
		}
		assertEqual(t, "HasNext", page.HasNext(), false)
	})
}

func TestCategoriesFunds_BuilderImmutability(t *testing.T) {
	t.Parallel()

	var seen []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RawQuery)
		writeJSON(t, w, http.StatusOK, `{"results":[],"total":0,"page":1,"page_size":250}`)
	})

	base := client.Categories.Funds("equity-large-cap")
	active := base.ActiveOnly(true)
	paged := base.Page(3).PageSize(10)

	if _, err := base.Do(t.Context()); err != nil {
		t.Fatalf("base.Do() unexpected error: %v", err)
	}
	if _, err := active.Do(t.Context()); err != nil {
		t.Fatalf("active.Do() unexpected error: %v", err)
	}
	if _, err := paged.Do(t.Context()); err != nil {
		t.Fatalf("paged.Do() unexpected error: %v", err)
	}

	want := []string{
		"active_only=false&page=1&page_size=250",
		"active_only=true&page=1&page_size=250",
		"active_only=false&page=3&page_size=10",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("observed queries = %v, want %v", seen, want)
	}
}

func TestCategoriesFunds_ValidationZeroNetwork(t *testing.T) {
	t.Parallel()

	client := newZeroNetworkClient(t)
	var nilCtx context.Context
	var nilSvc *mfnav.CategoriesService
	var zero mfnav.RequestCategoriesFunds

	tests := []struct {
		name string
		call func() error
	}{
		{name: "zero_value", call: func() error { _, err := zero.Do(t.Context()); return err }},
		{name: "nil_service", call: func() error { _, err := nilSvc.Funds("1").Do(t.Context()); return err }},
		{name: "nil_context", call: func() error { _, err := client.Categories.Funds("1").Do(nilCtx); return err }},
		{name: "empty_id", call: func() error { _, err := client.Categories.Funds("").Do(t.Context()); return err }},
		{name: "whitespace_id", call: func() error { _, err := client.Categories.Funds("   ").Do(t.Context()); return err }},
		{name: "dot_segment", call: func() error { _, err := client.Categories.Funds(".").Do(t.Context()); return err }},
		{name: "dotdot_segment", call: func() error { _, err := client.Categories.Funds("..").Do(t.Context()); return err }},
		{name: "zero_numeric_id", call: func() error { _, err := client.Categories.Funds("0").Do(t.Context()); return err }},
		{name: "negative_numeric_id", call: func() error { _, err := client.Categories.Funds("-5").Do(t.Context()); return err }},
		{name: "negative_overflow_id", call: func() error {
			_, err := client.Categories.Funds("-99999999999999999999999").Do(t.Context())
			return err
		}},
		{name: "page_zero", call: func() error { _, err := client.Categories.Funds("1").Page(0).Do(t.Context()); return err }},
		{name: "page_above_max", call: func() error { _, err := client.Categories.Funds("1").Page(1_000_001).Do(t.Context()); return err }},
		{name: "page_size_zero", call: func() error { _, err := client.Categories.Funds("1").PageSize(0).Do(t.Context()); return err }},
		{name: "page_size_above_max", call: func() error { _, err := client.Categories.Funds("1").PageSize(501).Do(t.Context()); return err }},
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

func TestCategoriesFunds_IterAndAll(t *testing.T) {
	t.Parallel()

	t.Run("iter_upgrades_unset_page_size_to_500", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("page") {
			case "2":
				assertRequest(t, r, "/api/categories/12/funds", map[string]string{
					"active_only": "true",
					"page":        "2",
					"page_size":   "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":201}],"total":502,"page":2,"page_size":500}`)
			case "3":
				assertRequest(t, r, "/api/categories/12/funds", map[string]string{
					"active_only": "true",
					"page":        "3",
					"page_size":   "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":301}],"total":502,"page":3,"page_size":500}`)
			default:
				t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		})

		var codes []int
		for item, err := range client.Categories.Funds("12").ActiveOnly(true).Page(2).Iter(t.Context()) {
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
			assertRequest(t, r, "/api/categories/12/funds", map[string]string{
				"active_only": "false",
				"page":        "1",
				"page_size":   "2",
			})
			writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":1},{"scheme_code":2}],"total":10,"page":1,"page_size":2}`)
		})

		var codes []int
		for item, err := range client.Categories.Funds("12").PageSize(2).Iter(t.Context()) {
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
				assertRequest(t, r, "/api/categories/12/funds", map[string]string{
					"active_only": "false",
					"page":        "1",
					"page_size":   "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":10},{"scheme_code":20}],"total":501,"page":1,"page_size":500}`)
			case "2":
				assertRequest(t, r, "/api/categories/12/funds", map[string]string{
					"active_only": "false",
					"page":        "2",
					"page_size":   "500",
				})
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":30}],"total":501,"page":2,"page_size":500}`)
			default:
				t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		})

		got, err := client.Categories.Funds("12").Page(4).PageSize(2).All(t.Context())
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
				writeJSON(t, w, http.StatusOK, `{"results":[{"scheme_code":10}],"total":501,"page":1,"page_size":500}`)
				return
			}
			writeJSON(t, w, http.StatusNotFound, `{"detail":"missing"}`)
		})

		got, err := client.Categories.Funds("12").All(t.Context())
		assertAPIError(t, err, http.StatusNotFound, mfnav.ErrNotFound)
		if got != nil {
			t.Errorf("All() slice on error = %v, want nil", got)
		}
	})
}

func TestCategoriesFunds_HTTPErrors(t *testing.T) {
	t.Parallel()

	t.Run("not_found", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusNotFound, `{"detail":"Category not found"}`)
		})
		_, err := client.Categories.Funds("unknown-slug").Do(t.Context())
		assertAPIError(t, err, http.StatusNotFound, mfnav.ErrNotFound)
	})

	t.Run("unprocessable_content", func(t *testing.T) {
		t.Parallel()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusUnprocessableEntity, `{"detail":[{"loc":["query","page"],"msg":"invalid"}]}`)
		})
		_, err := client.Categories.Funds("12").Do(t.Context())
		assertAPIError(t, err, http.StatusUnprocessableEntity, mfnav.ErrUnprocessableContent)
	})
}
