package mfnav

// DatesService accesses latest NAV date and daily snapshot endpoints.
// Access DatesService through [Client.Dates].
// A zero-value DatesService is not usable.
// DatesService is safe for concurrent use by multiple goroutines.
type DatesService struct {
	client *Client
}

// getClient returns the underlying [Client] or nil when ds is nil.
func (ds *DatesService) getClient() *Client {
	if ds == nil {
		return nil
	}
	return ds.client
}

// LatestDate represents the latest NAV date returned by GET /api/date/latest.
type LatestDate struct {
	LatestNAVDate string `json:"latest_nav_date"` // latest NAV date in YYYY-MM-DD format
}

// DateNAVPage represents one page of scheme NAVs returned by GET /api/date or GET /api/date/{nav_date}.
// On non-trading days, Data is empty and Total is 0.
type DateNAVPage struct {
	NAVDate    string        `json:"nav_date"`   // NAV snapshot date in YYYY-MM-DD format
	Data       []DateNAVItem `json:"data"`       // scheme NAV rows on the current page
	Total      int           `json:"total"`      // total scheme NAV rows for NAVDate
	Page       int           `json:"page"`       // current 1-based page number
	PageSize   int           `json:"page_size"`  // maximum rows per page
	Disclaimer string        `json:"disclaimer"` // data disclaimer from the API
}

// HasNext reports whether one or more pages follow dnp.
// If dnp is nil or dnp.Data is empty, HasNext returns false.
func (dnp *DateNAVPage) HasNext() bool {
	if dnp == nil {
		return false
	}
	return hasNextFlatPage(dnp.Page, dnp.PageSize, len(dnp.Data), dnp.Total)
}

// DateNAVItem represents one scheme NAV row in [DateNAVPage].
type DateNAVItem struct {
	SchemeCode   int      `json:"scheme_code"`    // AMFI scheme code
	SchemeName   string   `json:"scheme_name"`    // full scheme name
	FundHouse    string   `json:"fund_house"`     // AMC name
	ISIN         *string  `json:"isin"`           // primary ISIN or nil when unavailable
	Category     string   `json:"category"`       // SEBI category name
	SubCategory  *string  `json:"sub_category"`   // SEBI sub-category name or nil when none exists
	NAV          float64  `json:"nav"`            // scheme NAV in INR
	DayChangePct *float64 `json:"day_change_pct"` // daily NAV change in percent or nil when unavailable
}
