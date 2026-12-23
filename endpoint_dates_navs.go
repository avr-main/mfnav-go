package mfnav

import (
	"context"
	"fmt"
	"iter"
	"net/url"
	"strconv"
)

// RequestDatesNAVs builds a request for GET /api/date or GET /api/date/{nav_date}.
// A zero-value RequestDatesNAVs is not usable.
// Construct a RequestDatesNAVs with [DatesService.NAVs] and send the request with
// [RequestDatesNAVs.Do], [RequestDatesNAVs.Iter] or [RequestDatesNAVs.All].
// RequestDatesNAVs is safe for concurrent use by multiple goroutines.
type RequestDatesNAVs struct {
	client      *Client
	date        string
	dateSet     bool
	page        int
	pageSize    int
	pageSizeSet bool
}

// NAVs builds a [RequestDatesNAVs] for scheme NAV snapshots across all schemes.
// By default, NAVs targets GET /api/date for the latest trading date.
// Chain [RequestDatesNAVs.Date] to target GET /api/date/{nav_date} for one date.
// Call [RequestDatesNAVs.Do], [RequestDatesNAVs.Iter] or [RequestDatesNAVs.All] to fetch results.
func (ds *DatesService) NAVs() RequestDatesNAVs {
	return RequestDatesNAVs{
		client:   ds.getClient(),
		page:     defaultPage,
		pageSize: defaultPageSize,
	}
}

// Date sets the target NAV date in YYYY-MM-DD format and switches the request to
// GET /api/date/{nav_date}.
// When unset, [RequestDatesNAVs.Do] targets GET /api/date for the latest date.
// If date is empty or invalid, [RequestDatesNAVs.Do] returns an error that wraps
// [ErrInvalidArgument].
func (rdn RequestDatesNAVs) Date(date string) RequestDatesNAVs {
	rdn.date = date
	rdn.dateSet = true
	return rdn
}

// Page sets the 1-based page number to fetch, from 1 through 1000000.
// The default is 1.
func (rdn RequestDatesNAVs) Page(page int) RequestDatesNAVs {
	rdn.page = page
	return rdn
}

// PageSize sets the number of results per page, from 1 through 10000.
// When unset, the default is 250 for [RequestDatesNAVs.Do] and 10000 for
// [RequestDatesNAVs.Iter].
func (rdn RequestDatesNAVs) PageSize(pageSize int) RequestDatesNAVs {
	rdn.pageSize = pageSize
	rdn.pageSizeSet = true
	return rdn
}

// queryBuilder validates pagination parameters and returns encoded URL query values.
func (rdn RequestDatesNAVs) queryBuilder() (url.Values, error) {
	if err := validatePage(rdn.page, "RequestDatesNAVs"); err != nil {
		return nil, err
	}
	if err := validateLimit(rdn.pageSize, minPageSize, maxDataPageSize, "RequestDatesNAVs", "page_size"); err != nil {
		return nil, err
	}
	params := url.Values{}
	params.Set("page", strconv.Itoa(rdn.page))
	params.Set("page_size", strconv.Itoa(rdn.pageSize))
	return params, nil
}

// Do validates parameters and sends GET /api/date or GET /api/date/{nav_date} for one page of
// results.
// On non-trading dates, the server responds with 200 OK and an empty Data slice.
// If ctx is nil, validation fails or rdn comes from a zero value or nil [DatesService], Do
// returns an error that wraps [ErrInvalidArgument].
// If the server responds with a non-2xx status, Do returns an [*APIError].
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps
// [ErrResponseTooLarge].
func (rdn RequestDatesNAVs) Do(ctx context.Context) (*DateNAVPage, error) {
	if rdn.client == nil {
		return nil, fmt.Errorf("%w: RequestDatesNAVs must be created with Client.Dates.NAVs", ErrInvalidArgument)
	}
	path := "/api/date"
	if rdn.dateSet {
		navDate, err := validateDate(rdn.date, "RequestDatesNAVs", "nav_date")
		if err != nil {
			return nil, err
		}
		path = "/api/date/" + navDate
	}
	params, err := rdn.queryBuilder()
	if err != nil {
		return nil, err
	}
	var result DateNAVPage
	if err := rdn.client.makeRequest(ctx, path, params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Iter returns an [iter.Seq2] iterator that lazily fetches matching [DateNAVItem] rows across
// pages starting from the configured page.
// Iteration stops after the last page, on an error or when the caller stops ranging.
// When [RequestDatesNAVs.PageSize] is unset, Iter defaults to 10000 results per page.
// Validation, API and response-size errors match [RequestDatesNAVs.Do].
func (rdn RequestDatesNAVs) Iter(ctx context.Context) iter.Seq2[DateNAVItem, error] {
	// Upgrade unset page size to the endpoint maximum to lower API request count.
	if !rdn.pageSizeSet {
		rdn = rdn.PageSize(maxDataPageSize)
	}
	return iterPages(ctx, rdn.page, func(ctx context.Context, page int) ([]DateNAVItem, bool, error) {
		res, err := rdn.Page(page).Do(ctx)
		if err != nil {
			return nil, false, err
		}
		return res.Data, res.HasNext(), nil
	})
}

// All fetches all matching [DateNAVItem] rows sequentially from page 1 at 10000 results per page.
// All overrides chained [RequestDatesNAVs.Page] and [RequestDatesNAVs.PageSize] values.
// If a page request fails, All discards partial results and returns nil and the error.
// For large result sets, early stops or page-level checkpointing, use [RequestDatesNAVs.Iter]
// or [RequestDatesNAVs.Page] with [RequestDatesNAVs.Do].
func (rdn RequestDatesNAVs) All(ctx context.Context) ([]DateNAVItem, error) {
	return collectAll(rdn.Page(defaultPage).PageSize(maxDataPageSize).Iter(ctx))
}
