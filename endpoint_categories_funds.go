package mfnav

import (
	"context"
	"fmt"
	"iter"
	"net/url"
	"strconv"
)

// Default active_only flag for GET /api/categories/{id_or_slug}/funds.
const defaultCategoriesFundsActiveOnly = false

// RequestCategoriesFunds builds a request for GET /api/categories/{id_or_slug}/funds.
// A zero-value RequestCategoriesFunds is not usable.
// Construct a RequestCategoriesFunds with [CategoriesService.Funds] and send the request with
// [RequestCategoriesFunds.Do], [RequestCategoriesFunds.Iter] or [RequestCategoriesFunds.All].
// RequestCategoriesFunds is safe for concurrent use by multiple goroutines.
type RequestCategoriesFunds struct {
	client      *Client
	idOrSlug    string
	activeOnly  bool
	page        int
	pageSize    int
	pageSizeSet bool
}

// Funds builds a [RequestCategoriesFunds] for schemes in the SEBI category identified by idOrSlug.
// idOrSlug accepts a positive numeric ID as a string or a category URL slug.
// Call [RequestCategoriesFunds.Do], [RequestCategoriesFunds.Iter] or [RequestCategoriesFunds.All]
// to fetch results.
func (cs *CategoriesService) Funds(idOrSlug string) RequestCategoriesFunds {
	return RequestCategoriesFunds{
		client:     cs.getClient(),
		idOrSlug:   idOrSlug,
		activeOnly: defaultCategoriesFundsActiveOnly,
		page:       defaultPage,
		pageSize:   defaultPageSize,
	}
}

// ActiveOnly sets the active_only filter for category schemes.
// When activeOnly is true, [RequestCategoriesFunds.Do] fetches only active schemes.
// The default is false, and [RequestCategoriesFunds.Do] always sends the active_only parameter.
func (rcf RequestCategoriesFunds) ActiveOnly(activeOnly bool) RequestCategoriesFunds {
	rcf.activeOnly = activeOnly
	return rcf
}

// Page sets the 1-based page number to fetch, from 1 through 1000000.
// The default is 1.
func (rcf RequestCategoriesFunds) Page(page int) RequestCategoriesFunds {
	rcf.page = page
	return rcf
}

// PageSize sets the number of results per page, from 1 through 500.
// When unset, the default is 250 for [RequestCategoriesFunds.Do] and 500 for
// [RequestCategoriesFunds.Iter].
func (rcf RequestCategoriesFunds) PageSize(pageSize int) RequestCategoriesFunds {
	rcf.pageSize = pageSize
	rcf.pageSizeSet = true
	return rcf
}

// queryBuilder validates pagination and active_only parameters and returns encoded URL query values.
func (rcf RequestCategoriesFunds) queryBuilder() (url.Values, error) {
	if err := validatePage(rcf.page, "RequestCategoriesFunds"); err != nil {
		return nil, err
	}
	if err := validateLimit(rcf.pageSize, minPageSize, maxFundsPageSize, "RequestCategoriesFunds", "page_size"); err != nil {
		return nil, err
	}
	params := url.Values{}
	params.Set("page", strconv.Itoa(rcf.page))
	params.Set("page_size", strconv.Itoa(rcf.pageSize))
	params.Set("active_only", strconv.FormatBool(rcf.activeOnly))
	return params, nil
}

// Do validates parameters and sends GET /api/categories/{id_or_slug}/funds for one page of results.
// If ctx is nil, validation fails or rcf comes from a zero value or nil [CategoriesService], Do
// returns an error that wraps [ErrInvalidArgument].
// If the server responds with a non-2xx status, Do returns an [*APIError].
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps
// [ErrResponseTooLarge].
func (rcf RequestCategoriesFunds) Do(ctx context.Context) (*ResultsPage[CategoryFund], error) {
	if rcf.client == nil {
		return nil, fmt.Errorf("%w: RequestCategoriesFunds must be created with Client.Categories.Funds", ErrInvalidArgument)
	}
	escapedID, err := validateIDSegment(rcf.idOrSlug, "RequestCategoriesFunds", "id_or_slug")
	if err != nil {
		return nil, err
	}
	params, err := rcf.queryBuilder()
	if err != nil {
		return nil, err
	}
	var result ResultsPage[CategoryFund]
	path := "/api/categories/" + escapedID + "/funds"
	if err := rcf.client.makeRequest(ctx, path, params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Iter returns an [iter.Seq2] iterator that lazily fetches matching [CategoryFund] rows across
// pages starting from the configured page.
// Iteration stops after the last page, on an error or when the caller stops ranging.
// When [RequestCategoriesFunds.PageSize] is unset, Iter defaults to 500 results per page.
// Validation, API and response-size errors match [RequestCategoriesFunds.Do].
func (rcf RequestCategoriesFunds) Iter(ctx context.Context) iter.Seq2[CategoryFund, error] {
	// Upgrade unset page size to the endpoint maximum to lower API request count.
	if !rcf.pageSizeSet {
		rcf = rcf.PageSize(maxFundsPageSize)
	}
	return iterPages(ctx, rcf.page, func(ctx context.Context, page int) ([]CategoryFund, bool, error) {
		res, err := rcf.Page(page).Do(ctx)
		if err != nil {
			return nil, false, err
		}
		return res.Results, res.HasNext(), nil
	})
}

// All fetches all matching [CategoryFund] rows sequentially from page 1 at 500 results per page.
// All overrides chained [RequestCategoriesFunds.Page] and [RequestCategoriesFunds.PageSize] values.
// If a page request fails, All discards partial results and returns nil and the error.
// For large result sets, early stops or page-level checkpointing, use [RequestCategoriesFunds.Iter]
// or [RequestCategoriesFunds.Page] with [RequestCategoriesFunds.Do].
func (rcf RequestCategoriesFunds) All(ctx context.Context) ([]CategoryFund, error) {
	return collectAll(rcf.Page(defaultPage).PageSize(maxFundsPageSize).Iter(ctx))
}
