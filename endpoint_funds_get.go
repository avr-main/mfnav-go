package mfnav

import (
	"context"
	"fmt"
)

// RequestFundsGet builds a request for GET /api/funds/{id}.
// A zero-value RequestFundsGet is not usable.
// Construct a RequestFundsGet with [FundsService.Get] and send the request with
// [RequestFundsGet.Do].
// RequestFundsGet is safe for concurrent use by multiple goroutines.
type RequestFundsGet struct {
	client *Client
	id     string
}

// Get builds a [RequestFundsGet] for full scheme details, latest NAV, AUM and metrics.
// id accepts a positive AMFI scheme code as a string or an ISIN code.
// Call [RequestFundsGet.Do] to fetch the [*FundDetail].
func (fs *FundsService) Get(id string) RequestFundsGet {
	return RequestFundsGet{
		client: fs.getClient(),
		id:     id,
	}
}

// Do validates id and sends GET /api/funds/{id} for one [*FundDetail].
// If ctx is nil, validation fails or rfg comes from a zero value or nil [FundsService], Do returns
// an error that wraps [ErrInvalidArgument].
// If a shared ISIN has no single active scheme, the server responds with HTTP 409 Conflict.
// In that case, Do returns an [*APIError] matching [ErrConflict] with candidate scheme codes in
// [APIError.Detail].
// For other non-2xx responses, Do returns an [*APIError].
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps
// [ErrResponseTooLarge].
func (rfg RequestFundsGet) Do(ctx context.Context) (*FundDetail, error) {
	if rfg.client == nil {
		return nil, fmt.Errorf("%w: RequestFundsGet must be created with Client.Funds.Get", ErrInvalidArgument)
	}
	escapedID, err := validateIDSegment(rfg.id, "RequestFundsGet", "id")
	if err != nil {
		return nil, err
	}
	var result FundDetail
	if err := rfg.client.makeRequest(ctx, "/api/funds/"+escapedID, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
