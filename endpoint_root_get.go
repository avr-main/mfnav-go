package mfnav

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// RequestGet builds a low-level GET request for endpoints without a typed SDK method.
// A zero-value RequestGet is not usable.
// Construct a RequestGet with [Client.Get] and send the request with [RequestGet.Do].
// RequestGet is safe for concurrent use by multiple goroutines.
type RequestGet struct {
	client *Client
	path   string
	query  url.Values
}

// Get builds a [RequestGet] for a relative API path (for example, "/api/date/latest").
// Leading slashes are optional, and [RequestGet.Do] preserves trailing slashes.
// Do not include a scheme, host, query string or fragment in path.
// Pass query parameters with [RequestGet.Param], [RequestGet.AddParam] or [RequestGet.Query].
// Call [RequestGet.Do] to send the request.
func (c *Client) Get(path string) RequestGet {
	return RequestGet{
		client: c,
		path:   path,
	}
}

// cloneValues returns a deep copy of src so value-receiver query updates never alias shared maps or slices.
func cloneValues(src url.Values) url.Values {
	if len(src) == 0 {
		return url.Values{}
	}
	dst := make(url.Values, len(src))
	for k, vals := range src {
		dst[k] = slices.Clone(vals)
	}
	return dst
}

// Param sets one query parameter and replaces existing values for key.
func (rg RequestGet) Param(key, value string) RequestGet {
	q := cloneValues(rg.query)
	q.Set(key, value)
	rg.query = q
	return rg
}

// AddParam appends one value to a repeatable query parameter.
func (rg RequestGet) AddParam(key, value string) RequestGet {
	q := cloneValues(rg.query)
	q.Add(key, value)
	rg.query = q
	return rg
}

// Query merges params into the request query string.
// Keys in params replace existing values for those keys, and other keys stay unchanged.
func (rg RequestGet) Query(params url.Values) RequestGet {
	if len(params) == 0 {
		return rg
	}
	qry := cloneValues(rg.query)
	for k, vals := range params {
		qry[k] = slices.Clone(vals)
	}
	rg.query = qry
	return rg
}

// pathBuilder trims and validates the relative endpoint path for [RequestGet].
func (rg RequestGet) pathBuilder() (string, error) {
	path, err := validateQuery(rg.path, "RequestGet", "path")
	if err != nil {
		return "", err
	}
	for i := 0; i < len(path); i++ {
		if path[i] < 0x20 || path[i] == 0x7f {
			return "", fmt.Errorf("%w: RequestGet path must not contain control characters", ErrInvalidArgument)
		}
	}
	if strings.Contains(path, "://") || strings.HasPrefix(path, "//") {
		return "", fmt.Errorf("%w: RequestGet path must be a relative path, not a full URL (got %q)", ErrInvalidArgument, rg.path)
	}
	if strings.ContainsAny(path, "?#") {
		return "", fmt.Errorf("%w: RequestGet path must not contain query strings or fragments, use Param, AddParam or Query (got %q)", ErrInvalidArgument, rg.path)
	}
	return path, nil
}

// queryBuilder validates query parameter keys and returns the query values to encode.
func (rg RequestGet) queryBuilder() (url.Values, error) {
	if len(rg.query) == 0 {
		return nil, nil
	}
	for k := range rg.query {
		if strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("%w: RequestGet query parameter key must not be empty", ErrInvalidArgument)
		}
	}
	return rg.query, nil
}

// Do validates the path, query parameters and output destination, sends the HTTP GET request and
// decodes the JSON response body into output.
//
// output must be a non-nil pointer.
// If ctx is nil, validation fails or rg is not from [Client.Get], Do returns an error that wraps
// [ErrInvalidArgument].
// When the server responds with a non-2xx status, Do returns an [*APIError].
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps
// [ErrResponseTooLarge].
func (rg RequestGet) Do(ctx context.Context, output any) error {
	if rg.client == nil {
		return fmt.Errorf("%w: RequestGet must be created with Client.Get", ErrInvalidArgument)
	}
	if err := validateOutputPointer(output, "RequestGet"); err != nil {
		return err
	}
	path, err := rg.pathBuilder()
	if err != nil {
		return err
	}
	params, err := rg.queryBuilder()
	if err != nil {
		return err
	}
	return rg.client.makeRequest(ctx, path, params, output)
}
