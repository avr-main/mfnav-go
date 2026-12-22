package mfnav

import (
	"context"
	"fmt"
	"iter"
	"math"
)

// Shared defaults and bounds for paginated endpoints.
const (
	defaultPage      = 1
	minPage          = 1
	maxPage          = 1_000_000
	defaultPageSize  = 250
	minPageSize      = 1
	maxFundsPageSize = 500
	maxDataPageSize  = 10_000
)

// ResultsPage represents one page from endpoints that return the flat results envelope
// (search, plan, plan-option and category fund listings).
type ResultsPage[T any] struct {
	Results  []T `json:"results"`   // items on the current page
	Total    int `json:"total"`     // total matching items across all pages
	Page     int `json:"page"`      // current 1-based page number
	PageSize int `json:"page_size"` // maximum items requested per page
}

// HasNext reports whether one or more pages follow rp.
// If rp is nil or rp.Results is empty, HasNext returns false.
func (rp *ResultsPage[T]) HasNext() bool {
	if rp == nil {
		return false
	}
	return hasNextFlatPage(rp.Page, rp.PageSize, len(rp.Results), rp.Total)
}

// hasNextFlatPage reports whether more items remain after a flat-paginated response.
// If itemCount, page, pageSize or total is invalid, hasNextFlatPage returns false to prevent infinite loops.
func hasNextFlatPage(page, pageSize, itemCount, total int) bool {
	if itemCount <= 0 || page < minPage || pageSize <= 0 || total <= 0 {
		return false
	}
	if itemCount >= total {
		return false
	}
	// Guard against int overflow before multiplication.
	if page-1 > (math.MaxInt-itemCount)/pageSize {
		return false
	}
	return (page-1)*pageSize+itemCount < total
}

// iterPages returns a lazy [iter.Seq2] sequence that paginates a page-based endpoint from startPage.
// fetch returns the items on one page and reports whether one or more pages follow.
// Iteration stops after the last page, on an error or when the caller exits the loop.
func iterPages[T any](ctx context.Context, startPage int, fetch func(context.Context, int) ([]T, bool, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		for pageNum := startPage; ; pageNum++ {
			// Call the endpoint Do method through fetch so local validation runs.
			items, hasNext, err := fetch(ctx, pageNum)
			if err != nil {
				yield(zero, err)
				return
			}
			if len(items) == 0 {
				return
			}
			for _, item := range items {
				if !yield(item, nil) {
					return
				}
			}
			if !hasNext {
				return
			}
		}
	}
}

// collectAll reads all items from seq into one slice.
// If seq is nil, collectAll returns an error that wraps [ErrInvalidArgument].
// If an error occurs during iteration, collectAll discards partial results and returns nil and the error.
func collectAll[T any](seq iter.Seq2[T, error]) ([]T, error) {
	if seq == nil {
		return nil, fmt.Errorf("%w: iterator must not be nil", ErrInvalidArgument)
	}
	var items []T
	for item, err := range seq {
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}
