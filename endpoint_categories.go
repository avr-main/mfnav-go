package mfnav

// CategoriesService accesses SEBI category endpoints for mutual funds.
// Access CategoriesService through [Client.Categories].
// A zero-value CategoriesService is not usable.
// CategoriesService is safe for concurrent use by multiple goroutines.
type CategoriesService struct {
	client *Client
}

// getClient returns the underlying [Client] or nil when cs is nil.
func (cs *CategoriesService) getClient() *Client {
	if cs == nil {
		return nil
	}
	return cs.client
}

// Category represents one SEBI category entry returned by GET /api/categories/.
type Category struct {
	ID                int     `json:"id"`                  // unique category identifier
	Category          string  `json:"category"`            // SEBI category name
	SubCategory       *string `json:"sub_category"`        // SEBI sub-category name or nil when none exists
	Slug              string  `json:"slug"`                // URL slug for category lookup
	SchemeCount       int     `json:"scheme_count"`        // total schemes in the category
	ActiveSchemeCount int     `json:"active_scheme_count"` // active schemes in the category
}

// CategoryFund represents one mutual fund scheme returned by GET /api/categories/{id_or_slug}/funds.
//
// PlanType is "Direct", "Regular" or "Unknown".
// OptionType is "Growth", "IDCW" or "Other".
// For dormant schemes, ISIN, ISINReinvest, LatestNAVDate and LatestNAV can be nil.
type CategoryFund struct {
	SchemeCode    int      `json:"scheme_code"`     // AMFI scheme code
	SchemeName    string   `json:"scheme_name"`     // full scheme name
	FundHouse     string   `json:"fund_house"`      // AMC name
	PlanType      string   `json:"plan_type"`       // plan type ("Direct", "Regular" or "Unknown")
	OptionType    string   `json:"option_type"`     // option type ("Growth", "IDCW" or "Other")
	ISIN          *string  `json:"isin"`            // primary ISIN or nil when unavailable
	ISINReinvest  *string  `json:"isin_reinvest"`   // dividend reinvestment ISIN or nil when unavailable
	Category      string   `json:"category"`        // SEBI category name
	SubCategory   *string  `json:"sub_category"`    // SEBI sub-category name or nil when none exists
	LatestNAVDate *string  `json:"latest_nav_date"` // latest NAV date in YYYY-MM-DD format or nil when unavailable
	LatestNAV     *float64 `json:"latest_nav"`      // latest NAV in INR or nil when unavailable
	IsDormant     bool     `json:"is_dormant"`      // true when the scheme is dormant
}
