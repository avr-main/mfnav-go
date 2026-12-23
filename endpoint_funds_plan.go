package mfnav

import (
	"context"
	"fmt"
	"iter"
	"net/url"
	"strconv"
)

// RequestFundsPlan builds a request for GET /api/funds/{plan} or GET /api/funds/{plan}/{option}.
// A zero-value RequestFundsPlan is not usable.
// Construct a RequestFundsPlan with [FundsService.Plan] and send the request with
// [RequestFundsPlan.Do], [RequestFundsPlan.Iter] or [RequestFundsPlan.All].
// RequestFundsPlan is safe for concurrent use by multiple goroutines.
type RequestFundsPlan struct {
	client      *Client
	plan        string
	option      string
	optionSet   bool
	page        int
	pageSize    int
	pageSizeSet bool
}

// Plan builds a [RequestFundsPlan] for schemes filtered by plan ("direct" or "regular",
// case-insensitive).
// By default, Plan targets GET /api/funds/{plan}.
// Chain [RequestFundsPlan.Option] to target GET /api/funds/{plan}/{option}.
// Call [RequestFundsPlan.Do], [RequestFundsPlan.Iter] or [RequestFundsPlan.All] to fetch results.
func (fs *FundsService) Plan(plan string) RequestFundsPlan {
	return RequestFundsPlan{
		client:   fs.getClient(),
		plan:     plan,
		page:     defaultPage,
		pageSize: defaultPageSize,
	}
}

// Option sets the option filter ("growth" or "idcw", case-insensitive) and switches the request to
// GET /api/funds/{plan}/{option}.
// If option is empty or not allowed, [RequestFundsPlan.Do] returns an error that wraps
// [ErrInvalidArgument].
func (rfp RequestFundsPlan) Option(option string) RequestFundsPlan {
	rfp.option = option
	rfp.optionSet = true
	return rfp
}

// Page sets the 1-based page number to fetch, from 1 through 1000000.
// The default is 1.
func (rfp RequestFundsPlan) Page(page int) RequestFundsPlan {
	rfp.page = page
	return rfp
}

// PageSize sets the number of results per page, from 1 through 500.
// When unset, the default is 250 for [RequestFundsPlan.Do] and 500 for [RequestFundsPlan.Iter].
func (rfp RequestFundsPlan) PageSize(pageSize int) RequestFundsPlan {
	rfp.pageSize = pageSize
	rfp.pageSizeSet = true
	return rfp
}

// queryBuilder validates pagination parameters and returns encoded URL query values.
func (rfp RequestFundsPlan) queryBuilder() (url.Values, error) {
	if err := validatePage(rfp.page, "RequestFundsPlan"); err != nil {
		return nil, err
	}
	if err := validateLimit(rfp.pageSize, minPageSize, maxFundsPageSize, "RequestFundsPlan", "page_size"); err != nil {
		return nil, err
	}
	params := url.Values{}
	params.Set("page", strconv.Itoa(rfp.page))
	params.Set("page_size", strconv.Itoa(rfp.pageSize))
	return params, nil
}

// Do validates parameters and sends GET /api/funds/{plan} or GET /api/funds/{plan}/{option} for
// one page of results.
// If ctx is nil, validation fails or rfp comes from a zero value or nil [FundsService], Do returns
// an error that wraps [ErrInvalidArgument].
// If the server responds with a non-2xx status, Do returns an [*APIError].
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps
// [ErrResponseTooLarge].
func (rfp RequestFundsPlan) Do(ctx context.Context) (*ResultsPage[FundSummary], error) {
	if rfp.client == nil {
		return nil, fmt.Errorf("%w: RequestFundsPlan must be created with Client.Funds.Plan", ErrInvalidArgument)
	}
	plan, err := validateAllowed(rfp.plan, allowedPlans, "RequestFundsPlan", "plan")
	if err != nil {
		return nil, err
	}
	path := "/api/funds/" + plan
	if rfp.optionSet {
		option, err := validateAllowed(rfp.option, allowedOptions, "RequestFundsPlan", "option")
		if err != nil {
			return nil, err
		}
		path += "/" + option
	}
	params, err := rfp.queryBuilder()
	if err != nil {
		return nil, err
	}
	var result ResultsPage[FundSummary]
	if err := rfp.client.makeRequest(ctx, path, params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Iter returns an [iter.Seq2] iterator that lazily fetches matching [FundSummary] rows across pages
// starting from the configured page.
// Iteration stops after the last page, on an error or when the caller stops ranging.
// When [RequestFundsPlan.PageSize] is unset, Iter defaults to 500 results per page.
// Validation, API and response-size errors match [RequestFundsPlan.Do].
func (rfp RequestFundsPlan) Iter(ctx context.Context) iter.Seq2[FundSummary, error] {
	// Upgrade unset page size to the endpoint maximum to lower API request count.
	if !rfp.pageSizeSet {
		rfp = rfp.PageSize(maxFundsPageSize)
	}
	return iterPages(ctx, rfp.page, func(ctx context.Context, page int) ([]FundSummary, bool, error) {
		res, err := rfp.Page(page).Do(ctx)
		if err != nil {
			return nil, false, err
		}
		return res.Results, res.HasNext(), nil
	})
}

// All fetches all matching [FundSummary] rows sequentially from page 1 at 500 results per page.
// All overrides chained [RequestFundsPlan.Page] and [RequestFundsPlan.PageSize] values.
// If a page request fails, All discards partial results and returns nil and the error.
// For large result sets, early stops or page-level checkpointing, use [RequestFundsPlan.Iter] or
// [RequestFundsPlan.Page] with [RequestFundsPlan.Do].
func (rfp RequestFundsPlan) All(ctx context.Context) ([]FundSummary, error) {
	return collectAll(rfp.Page(defaultPage).PageSize(maxFundsPageSize).Iter(ctx))
}
