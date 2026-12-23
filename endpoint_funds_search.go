package mfnav

import (
	"context"
	"fmt"
	"iter"
	"net/url"
	"strconv"
)

// Query length bounds for GET /api/funds/search.
const (
	minFundsSearchQueryLen    = 2
	maxFundsSearchQueryLen    = 200
	minFundsSearchCategoryLen = 1
	maxFundsSearchCategoryLen = 80
)

// RequestFundsSearch builds a request for GET /api/funds/search.
// A zero-value RequestFundsSearch is not usable.
// Construct a RequestFundsSearch with [FundsService.Search] and send the request with
// [RequestFundsSearch.Do], [RequestFundsSearch.Iter] or [RequestFundsSearch.All].
// RequestFundsSearch is safe for concurrent use by multiple goroutines.
type RequestFundsSearch struct {
	client      *Client
	query       string
	querySet    bool
	category    string
	categorySet bool
	page        int
	pageSize    int
	pageSizeSet bool
}

// Search builds a [RequestFundsSearch] to search mutual fund schemes by text query or category.
// Call [RequestFundsSearch.Do], [RequestFundsSearch.Iter] or [RequestFundsSearch.All] to fetch
// results.
func (fs *FundsService) Search() RequestFundsSearch {
	return RequestFundsSearch{
		client:   fs.getClient(),
		page:     defaultPage,
		pageSize: defaultPageSize,
	}
}

// Query sets the search query q, from 2 through 200 characters after trimming whitespace.
// If query is empty or outside that range, [RequestFundsSearch.Do] returns an error that wraps
// [ErrInvalidArgument].
func (rfs RequestFundsSearch) Query(query string) RequestFundsSearch {
	rfs.query = query
	rfs.querySet = true
	return rfs
}

// Category sets the SEBI category filter, from 1 through 80 characters after trimming whitespace.
// If category is empty or outside that range, [RequestFundsSearch.Do] returns an error that wraps
// [ErrInvalidArgument].
func (rfs RequestFundsSearch) Category(category string) RequestFundsSearch {
	rfs.category = category
	rfs.categorySet = true
	return rfs
}

// Page sets the 1-based page number to fetch, from 1 through 1000000.
// The default is 1.
func (rfs RequestFundsSearch) Page(page int) RequestFundsSearch {
	rfs.page = page
	return rfs
}

// PageSize sets the number of results per page, from 1 through 500.
// When unset, the default is 250 for [RequestFundsSearch.Do] and 500 for [RequestFundsSearch.Iter].
func (rfs RequestFundsSearch) PageSize(pageSize int) RequestFundsSearch {
	rfs.pageSize = pageSize
	rfs.pageSizeSet = true
	return rfs
}

// queryBuilder validates search and pagination parameters and returns encoded URL query values.
func (rfs RequestFundsSearch) queryBuilder() (url.Values, error) {
	if err := validatePage(rfs.page, "RequestFundsSearch"); err != nil {
		return nil, err
	}
	if err := validateLimit(rfs.pageSize, minPageSize, maxFundsPageSize, "RequestFundsSearch", "page_size"); err != nil {
		return nil, err
	}
	params := url.Values{}
	params.Set("page", strconv.Itoa(rfs.page))
	params.Set("page_size", strconv.Itoa(rfs.pageSize))

	if rfs.querySet {
		q, err := validateQueryLength(rfs.query, minFundsSearchQueryLen, maxFundsSearchQueryLen, "RequestFundsSearch", "q")
		if err != nil {
			return nil, err
		}
		params.Set("q", q)
	}
	if rfs.categorySet {
		category, err := validateQueryLength(rfs.category, minFundsSearchCategoryLen, maxFundsSearchCategoryLen, "RequestFundsSearch", "category")
		if err != nil {
			return nil, err
		}
		params.Set("category", category)
	}
	return params, nil
}

// Do validates parameters and sends GET /api/funds/search for one page of results.
// If ctx is nil, validation fails or rfs comes from a zero value or nil [FundsService], Do returns
// an error that wraps [ErrInvalidArgument].
// If the server responds with a non-2xx status, Do returns an [*APIError].
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps
// [ErrResponseTooLarge].
func (rfs RequestFundsSearch) Do(ctx context.Context) (*ResultsPage[FundSummary], error) {
	if rfs.client == nil {
		return nil, fmt.Errorf("%w: RequestFundsSearch must be created with Client.Funds.Search", ErrInvalidArgument)
	}
	params, err := rfs.queryBuilder()
	if err != nil {
		return nil, err
	}
	var result ResultsPage[FundSummary]
	if err := rfs.client.makeRequest(ctx, "/api/funds/search", params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Iter returns an [iter.Seq2] iterator that lazily fetches matching [FundSummary] rows across pages
// starting from the configured page.
// Iteration stops after the last page, on an error or when the caller stops ranging.
// When [RequestFundsSearch.PageSize] is unset, Iter defaults to 500 results per page.
// Validation, API and response-size errors match [RequestFundsSearch.Do].
func (rfs RequestFundsSearch) Iter(ctx context.Context) iter.Seq2[FundSummary, error] {
	// Upgrade unset page size to the endpoint maximum to lower API request count.
	if !rfs.pageSizeSet {
		rfs = rfs.PageSize(maxFundsPageSize)
	}
	return iterPages(ctx, rfs.page, func(ctx context.Context, page int) ([]FundSummary, bool, error) {
		res, err := rfs.Page(page).Do(ctx)
		if err != nil {
			return nil, false, err
		}
		return res.Results, res.HasNext(), nil
	})
}

// All fetches all matching [FundSummary] rows sequentially from page 1 at 500 results per page.
// All overrides chained [RequestFundsSearch.Page] and [RequestFundsSearch.PageSize] values.
// If a page request fails, All discards partial results and returns nil and the error.
// For large result sets, early stops or page-level checkpointing, use [RequestFundsSearch.Iter] or
// [RequestFundsSearch.Page] with [RequestFundsSearch.Do].
func (rfs RequestFundsSearch) All(ctx context.Context) ([]FundSummary, error) {
	return collectAll(rfs.Page(defaultPage).PageSize(maxFundsPageSize).Iter(ctx))
}
