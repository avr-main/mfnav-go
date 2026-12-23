package mfnav

import (
	"context"
	"fmt"
	"iter"
)

// RequestCategoriesList builds a request for GET /api/categories/.
// A zero-value RequestCategoriesList is not usable.
// Construct a RequestCategoriesList with [CategoriesService.List] and send the request with
// [RequestCategoriesList.Do] or [RequestCategoriesList.Iter].
// RequestCategoriesList is safe for concurrent use by multiple goroutines.
type RequestCategoriesList struct {
	client *Client
}

// List builds a [RequestCategoriesList] for all SEBI categories and scheme counts.
// Call [RequestCategoriesList.Do] or [RequestCategoriesList.Iter] to fetch results.
func (cs *CategoriesService) List() RequestCategoriesList {
	return RequestCategoriesList{
		client: cs.getClient(),
	}
}

// Do sends GET /api/categories/ and returns all [Category] entries from the unpaginated response.
// The server exposes GET /api/categories/count/ as an identical alias.
// If ctx is nil or rcl comes from a zero value or nil [CategoriesService], Do returns an error
// that wraps [ErrInvalidArgument].
// If the server responds with a non-2xx status, Do returns an [*APIError].
// If a 2xx response body is larger than the configured size limit, Do returns an error that wraps
// [ErrResponseTooLarge].
func (rcl RequestCategoriesList) Do(ctx context.Context) ([]Category, error) {
	if rcl.client == nil {
		return nil, fmt.Errorf("%w: RequestCategoriesList must be created with Client.Categories.List", ErrInvalidArgument)
	}
	var envelope struct {
		Results []Category `json:"results"`
	}
	// Preserve the trailing slash so the server responds directly without a redirect.
	if err := rcl.client.makeRequest(ctx, "/api/categories/", nil, &envelope); err != nil {
		return nil, err
	}
	return envelope.Results, nil
}

// Iter returns an [iter.Seq2] iterator over all [Category] entries from GET /api/categories/.
// When ranging starts, Iter calls [RequestCategoriesList.Do].
// Iteration stops after the last entry, on an error or when the caller stops ranging.
// Validation, API and response-size errors match [RequestCategoriesList.Do].
func (rcl RequestCategoriesList) Iter(ctx context.Context) iter.Seq2[Category, error] {
	return func(yield func(Category, error) bool) {
		items, err := rcl.Do(ctx)
		if err != nil {
			var zero Category
			yield(zero, err)
			return
		}
		for _, item := range items {
			if !yield(item, nil) {
				return
			}
		}
	}
}
