package mfnav

import (
	"context"
	"fmt"
)

// RequestDatesLatest builds a request for GET /api/date/latest.
// A zero-value RequestDatesLatest is not usable.
// Construct a RequestDatesLatest with [DatesService.Latest] and send the request with
// [RequestDatesLatest.Do].
// RequestDatesLatest is safe for concurrent use by multiple goroutines.
type RequestDatesLatest struct {
	client *Client
}

// Latest builds a [RequestDatesLatest] for the latest NAV date stored by the API.
// Call [RequestDatesLatest.Do] before [DatesService.NAVs] with a date to check the latest trading date.
func (ds *DatesService) Latest() RequestDatesLatest {
	return RequestDatesLatest{
		client: ds.getClient(),
	}
}

// Do sends GET /api/date/latest and returns the latest [*LatestDate].
// If ctx is nil or rdl comes from a zero value or nil [DatesService], Do returns an error
// that wraps [ErrInvalidArgument].
// If the server responds with a non-2xx status, Do returns an [*APIError].
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps
// [ErrResponseTooLarge].
func (rdl RequestDatesLatest) Do(ctx context.Context) (*LatestDate, error) {
	if rdl.client == nil {
		return nil, fmt.Errorf("%w: RequestDatesLatest must be created with Client.Dates.Latest", ErrInvalidArgument)
	}
	var result LatestDate
	if err := rdl.client.makeRequest(ctx, "/api/date/latest", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
