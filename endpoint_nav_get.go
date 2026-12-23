package mfnav

import (
	"context"
	"fmt"
	"iter"
	"net/url"
	"strconv"
)

// RequestNAVHistory builds a request for GET /api/nav/{id}.
// A zero-value RequestNAVHistory is not usable.
// Construct a RequestNAVHistory with [NAVService.Get] and send the request with
// [RequestNAVHistory.Do], [RequestNAVHistory.Iter] or [RequestNAVHistory.All].
// RequestNAVHistory is safe for concurrent use by multiple goroutines.
type RequestNAVHistory struct {
	client       *Client
	id           string
	startDate    string
	startDateSet bool
	endDate      string
	endDateSet   bool
	page         int
	pageSize     int
	pageSizeSet  bool
}

// Get builds a [RequestNAVHistory] for historical NAV rows of one scheme.
// Pass an AMFI scheme code (for example, "100641") or an ISIN (for example, "INF200K01LJ4") as id.
// If an ISIN maps to two or more schemes with no single active scheme, the server responds with HTTP 409 ([ErrConflict]).
// Call [RequestNAVHistory.Do], [RequestNAVHistory.Iter] or [RequestNAVHistory.All] to send requests.
func (ns *NAVService) Get(id string) RequestNAVHistory {
	return RequestNAVHistory{
		client:   ns.getClient(),
		id:       id,
		page:     defaultPage,
		pageSize: defaultPageSize,
	}
}

// StartDate sets the inclusive start date in YYYY-MM-DD format.
// If date is empty or malformed, [RequestNAVHistory.Do] returns an error that wraps [ErrInvalidArgument].
func (rnh RequestNAVHistory) StartDate(date string) RequestNAVHistory {
	rnh.startDate = date
	rnh.startDateSet = true
	return rnh
}

// EndDate sets the inclusive end date in YYYY-MM-DD format.
// If date is empty, malformed or earlier than [RequestNAVHistory.StartDate],
// [RequestNAVHistory.Do] returns an error that wraps [ErrInvalidArgument].
func (rnh RequestNAVHistory) EndDate(date string) RequestNAVHistory {
	rnh.endDate = date
	rnh.endDateSet = true
	return rnh
}

// Page sets the 1-based page number from 1 through 1000000.
// The default is 1.
func (rnh RequestNAVHistory) Page(page int) RequestNAVHistory {
	rnh.page = page
	return rnh
}

// PageSize sets the maximum rows per page from 1 through 10000.
// By default, [RequestNAVHistory.Do] requests 250 rows per page and [RequestNAVHistory.Iter] requests 10000 rows per page.
func (rnh RequestNAVHistory) PageSize(size int) RequestNAVHistory {
	rnh.pageSize = size
	rnh.pageSizeSet = true
	return rnh
}

// queryBuilder validates NAV history parameters and encodes them as URL query values.
func (rnh RequestNAVHistory) queryBuilder() (url.Values, error) {
	if err := validatePage(rnh.page, "RequestNAVHistory"); err != nil {
		return nil, err
	}
	if err := validateLimit(rnh.pageSize, minPageSize, maxDataPageSize, "RequestNAVHistory", "page_size"); err != nil {
		return nil, err
	}
	start, end, err := validateDateRange(rnh.startDate, rnh.startDateSet, rnh.endDate, rnh.endDateSet, "RequestNAVHistory")
	if err != nil {
		return nil, err
	}
	params := url.Values{}
	params.Set("page", strconv.Itoa(rnh.page))
	params.Set("page_size", strconv.Itoa(rnh.pageSize))
	if start != "" {
		params.Set("start_date", start)
	}
	if end != "" {
		params.Set("end_date", end)
	}
	return params, nil
}

// Do validates parameters and sends GET /api/nav/{id}.
// If ctx is nil or validation fails, Do returns an error that wraps [ErrInvalidArgument].
// If rnh comes from a zero value or a nil [NAVService], Do also returns an error that wraps [ErrInvalidArgument].
// If the server responds with a non-2xx status, Do returns an [*APIError].
// If an ISIN is ambiguous on the server, the [*APIError] matches [ErrConflict] with HTTP 409.
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps [ErrResponseTooLarge].
func (rnh RequestNAVHistory) Do(ctx context.Context) (*NAVHistoryPage, error) {
	if rnh.client == nil {
		return nil, fmt.Errorf("%w: RequestNAVHistory must be created with Client.NAV.Get", ErrInvalidArgument)
	}
	id, err := validateIDSegment(rnh.id, "RequestNAVHistory", "id")
	if err != nil {
		return nil, err
	}
	params, err := rnh.queryBuilder()
	if err != nil {
		return nil, err
	}
	var result NAVHistoryPage
	if err := rnh.client.makeRequest(ctx, "/api/nav/"+id, params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Iter returns an iterator over [NAVPoint] rows from [RequestNAVHistory.Page] onward.
// Without an explicit [RequestNAVHistory.PageSize] call, Iter sets page_size to 10000 to reduce HTTP requests.
// If a page request fails, Iter yields a zero [NAVPoint] and the error, then stops.
func (rnh RequestNAVHistory) Iter(ctx context.Context) iter.Seq2[NAVPoint, error] {
	if !rnh.pageSizeSet {
		rnh = rnh.PageSize(maxDataPageSize)
	}
	return iterPages(ctx, rnh.page, func(ctx context.Context, page int) ([]NAVPoint, bool, error) {
		resp, err := rnh.Page(page).Do(ctx)
		if err != nil {
			return nil, false, err
		}
		return resp.Data, resp.HasNext(), nil
	})
}

// All fetches all [NAVPoint] rows from page 1 with page_size 10000.
// All overrides any prior [RequestNAVHistory.Page] or [RequestNAVHistory.PageSize] setting.
// If a page request fails, All returns nil and that error.
func (rnh RequestNAVHistory) All(ctx context.Context) ([]NAVPoint, error) {
	return collectAll(rnh.Page(defaultPage).PageSize(maxDataPageSize).Iter(ctx))
}
