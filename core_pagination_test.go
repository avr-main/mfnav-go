package mfnav

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
)

func TestPaginationConstants(t *testing.T) {
	t.Parallel()

	if defaultPage != 1 || minPage != 1 || maxPage != 1_000_000 {
		t.Errorf("page bounds = (%d, %d, %d), want (1, 1, 1000000)", defaultPage, minPage, maxPage)
	}
	if defaultPageSize != 250 || minPageSize != 1 || maxFundsPageSize != 500 || maxDataPageSize != 10_000 {
		t.Errorf("page_size bounds = (%d, %d, %d, %d), want (250, 1, 500, 10000)", defaultPageSize, minPageSize, maxFundsPageSize, maxDataPageSize)
	}
}

func TestResultsPage_HasNext(t *testing.T) {
	t.Parallel()

	var nilPage *ResultsPage[int]
	if nilPage.HasNext() {
		t.Errorf("(*ResultsPage[int])(nil).HasNext() = true, want false")
	}

	tests := []struct {
		name string
		page ResultsPage[int]
		want bool
	}{
		{
			name: "more_pages",
			page: ResultsPage[int]{Results: []int{1, 2}, Page: 1, PageSize: 2, Total: 5},
			want: true,
		},
		{
			name: "middle_page_more_remaining",
			page: ResultsPage[int]{Results: []int{3, 4}, Page: 2, PageSize: 2, Total: 5},
			want: true,
		},
		{
			name: "partial_last_page",
			page: ResultsPage[int]{Results: []int{5}, Page: 3, PageSize: 2, Total: 5},
			want: false,
		},
		{
			name: "exact_last_page",
			page: ResultsPage[int]{Results: []int{3, 4}, Page: 2, PageSize: 2, Total: 4},
			want: false,
		},
		{
			name: "empty_results_stops_loop",
			page: ResultsPage[int]{Results: nil, Page: 1, PageSize: 2, Total: 5},
			want: false,
		},
		{
			name: "zero_page",
			page: ResultsPage[int]{Results: []int{1}, Page: 0, PageSize: 2, Total: 5},
			want: false,
		},
		{
			name: "zero_page_size",
			page: ResultsPage[int]{Results: []int{1}, Page: 1, PageSize: 0, Total: 5},
			want: false,
		},
		{
			name: "zero_total",
			page: ResultsPage[int]{Results: []int{1}, Page: 1, PageSize: 2, Total: 0},
			want: false,
		},
		{
			name: "item_count_equals_total",
			page: ResultsPage[int]{Results: []int{1, 2}, Page: 1, PageSize: 1, Total: 2},
			want: false,
		},
		{
			name: "int_overflow_guard",
			page: ResultsPage[int]{Results: []int{1}, Page: math.MaxInt, PageSize: 2, Total: math.MaxInt},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.page.HasNext(); got != tc.want {
				t.Errorf("ResultsPage%+v.HasNext() = %t, want %t", tc.page, got, tc.want)
			}
		})
	}
}

func TestIterPagesAndCollectAll(t *testing.T) {
	t.Parallel()

	t.Run("multi_page_full_walk", func(t *testing.T) {
		t.Parallel()
		var fetched []int
		seq := iterPages(t.Context(), 2, func(_ context.Context, page int) ([]int, bool, error) {
			fetched = append(fetched, page)
			switch page {
			case 2:
				return []int{10, 20}, true, nil
			case 3:
				return []int{30}, false, nil
			default:
				t.Fatalf("unexpected page %d", page)
				return nil, false, nil
			}
		})

		got, err := collectAll(seq)
		if err != nil {
			t.Fatalf("collectAll() unexpected error: %v", err)
		}
		if !slices.Equal(got, []int{10, 20, 30}) {
			t.Errorf("collectAll() = %v, want [10 20 30]", got)
		}
		if !slices.Equal(fetched, []int{2, 3}) {
			t.Errorf("fetched pages = %v, want [2 3]", fetched)
		}
	})

	t.Run("early_stop_avoids_next_page", func(t *testing.T) {
		t.Parallel()
		calls := 0
		seq := iterPages(t.Context(), 1, func(_ context.Context, page int) ([]int, bool, error) {
			calls++
			return []int{page * 10, page*10 + 1}, true, nil
		})

		var got []int
		for item, err := range seq {
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got = append(got, item)
			if len(got) == 1 {
				break
			}
		}
		if !slices.Equal(got, []int{10}) {
			t.Errorf("got = %v, want [10]", got)
		}
		if calls != 1 {
			t.Errorf("fetch calls = %d, want 1", calls)
		}
	})

	t.Run("empty_page_stops_iteration", func(t *testing.T) {
		t.Parallel()
		calls := 0
		seq := iterPages(t.Context(), 1, func(_ context.Context, _ int) ([]int, bool, error) {
			calls++
			return nil, true, nil
		})

		got, err := collectAll(seq)
		if err != nil {
			t.Fatalf("collectAll() unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("collectAll() = %v, want empty", got)
		}
		if calls != 1 {
			t.Errorf("fetch calls = %d, want 1", calls)
		}
	})

	t.Run("error_mid_iteration_discards_partial_results", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("boom")
		seq := iterPages(t.Context(), 1, func(_ context.Context, page int) ([]int, bool, error) {
			if page == 1 {
				return []int{1, 2}, true, nil
			}
			return nil, false, boom
		})

		got, err := collectAll(seq)
		if !errors.Is(err, boom) {
			t.Fatalf("collectAll() err = %v, want %v", err, boom)
		}
		if got != nil {
			t.Errorf("collectAll() items = %v, want nil on error", got)
		}
	})

	t.Run("collect_all_nil_seq", func(t *testing.T) {
		t.Parallel()
		got, err := collectAll[int](nil)
		if !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("collectAll(nil) err = %v, want ErrInvalidArgument", err)
		}
		if got != nil {
			t.Errorf("collectAll(nil) items = %v, want nil", got)
		}
	})
}
