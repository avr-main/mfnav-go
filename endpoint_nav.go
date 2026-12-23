package mfnav

// NAVService accesses historical NAV endpoints.
// Access NAVService through [Client.NAV].
// A zero-value NAVService is not usable.
// NAVService is safe for concurrent use by multiple goroutines.
type NAVService struct {
	client *Client
}

// getClient returns the underlying [*Client].
// If ns is nil, getClient returns nil.
func (ns *NAVService) getClient() *Client {
	if ns == nil {
		return nil
	}
	return ns.client
}

// NAVHistoryPage represents one page of historical NAV data from GET /api/nav/{id}.
// The API orders Data from newest date to oldest date.
type NAVHistoryPage struct {
	FundDetails FundSummary `json:"fund_details"` // metadata for the requested scheme
	Data        []NAVPoint  `json:"data"`         // historical NAV rows on the current page
	Total       int         `json:"total"`        // total NAV rows across all pages
	Page        int         `json:"page"`         // 1-based page number
	PageSize    int         `json:"page_size"`    // maximum rows per page
	Disclaimer  string      `json:"disclaimer"`   // data disclaimer from the API
}

// HasNext reports whether one more page follows nhp.
// If nhp is nil, HasNext returns false.
func (nhp *NAVHistoryPage) HasNext() bool {
	if nhp == nil {
		return false
	}
	return hasNextFlatPage(nhp.Page, nhp.PageSize, len(nhp.Data), nhp.Total)
}

// NAVPoint represents one daily NAV observation in [NAVHistoryPage].
type NAVPoint struct {
	NAVDate      string   `json:"nav_date"`       // NAV date in YYYY-MM-DD format
	NAV          float64  `json:"nav"`            // scheme NAV in INR
	DayChangePct *float64 `json:"day_change_pct"` // daily NAV change in percent or nil when unavailable
}
