package mfnav

// FundsService accesses mutual fund search, detail and plan-listing endpoints.
// Access FundsService through [Client.Funds].
// A zero-value FundsService is not usable.
// FundsService is safe for concurrent use by multiple goroutines.
type FundsService struct {
	client *Client
}

// getClient returns the underlying [Client] or nil when fs is nil.
func (fs *FundsService) getClient() *Client {
	if fs == nil {
		return nil
	}
	return fs.client
}

// FundSummary represents one mutual fund scheme returned by fund search, plan listings and NAV
// history responses.
//
// PlanType is "Direct", "Regular" or "Unknown".
// OptionType is "Growth", "IDCW" or "Other".
type FundSummary struct {
	SchemeCode   int     `json:"scheme_code"`   // AMFI scheme code
	SchemeName   string  `json:"scheme_name"`   // full scheme name
	FundHouse    string  `json:"fund_house"`    // AMC name
	PlanType     string  `json:"plan_type"`     // plan type ("Direct", "Regular" or "Unknown")
	OptionType   string  `json:"option_type"`   // option type ("Growth", "IDCW" or "Other")
	ISIN         *string `json:"isin"`          // primary ISIN or nil when unavailable
	ISINReinvest *string `json:"isin_reinvest"` // dividend reinvestment ISIN or nil when unavailable
	Category     string  `json:"category"`      // SEBI category name
	SubCategory  *string `json:"sub_category"`  // SEBI sub-category name or nil when none exists
}

// FundDetail represents full scheme metadata, latest NAV, AMFI Average AUM and calculated metrics
// returned by GET /api/funds/{id}.
//
// PlanType is "Direct", "Regular" or "Unknown".
// OptionType is "Growth", "IDCW" or "Other".
// AverageAUMLakhs is in INR lakhs (100 lakhs equals 1 INR crore).
// AUMPeriod, AUMPeriodEnd and AverageAUMLakhs are nil when AMFI reports no AUM for the scheme.
// DailyMetrics and CategoryMetrics are nil when unavailable.
type FundDetail struct {
	SchemeCode          int              `json:"scheme_code"`            // AMFI scheme code
	SchemeName          string           `json:"scheme_name"`            // full scheme name
	FundHouse           string           `json:"fund_house"`             // AMC name
	PlanType            string           `json:"plan_type"`              // plan type ("Direct", "Regular" or "Unknown")
	OptionType          string           `json:"option_type"`            // option type ("Growth", "IDCW" or "Other")
	ISIN                *string          `json:"isin"`                   // primary ISIN or nil when unavailable
	ISINReinvest        *string          `json:"isin_reinvest"`          // dividend reinvestment ISIN or nil when unavailable
	Category            string           `json:"category"`               // SEBI category name
	SubCategory         *string          `json:"sub_category"`           // SEBI sub-category name or nil when none exists
	FundHouseSlug       string           `json:"fund_house_slug"`        // URL slug for the AMC page
	CategorySlug        string           `json:"category_slug"`          // URL slug for the category page
	LatestNAVDate       *string          `json:"latest_nav_date"`        // latest NAV date in YYYY-MM-DD format or nil when unavailable
	LatestNAV           *float64         `json:"latest_nav"`             // latest NAV in INR or nil when unavailable
	LatestDayChangePct  *float64         `json:"latest_day_change_pct"`  // latest daily change in percent or nil when unavailable
	EarliestNAVDate     *string          `json:"earliest_nav_date"`      // earliest NAV date in YYYY-MM-DD format or nil when unavailable
	SchemeLaunchDate    *string          `json:"scheme_launch_date"`     // scheme launch date in YYYY-MM-DD format or nil when unavailable
	SchemeNFOClosedDate *string          `json:"scheme_nfo_closed_date"` // NFO closing date in YYYY-MM-DD format or nil when unavailable
	FundStructure       *string          `json:"fund_structure"`         // scheme structure (for example, "Open Ended") or nil when unavailable
	AUMPeriod           *string          `json:"aum_period"`             // AUM period label from AMFI or nil when unavailable
	AUMPeriodEnd        *string          `json:"aum_period_end"`         // end date of the AUM period in YYYY-MM-DD format or nil when unavailable
	AverageAUMLakhs     *float64         `json:"average_aum_lakhs"`      // AMFI Average AUM in INR lakhs or nil when unavailable
	DailyMetrics        *DailyMetrics    `json:"daily_metrics"`          // trailing return and risk metrics or nil when unavailable
	CategoryMetrics     *CategoryMetrics `json:"category_metrics"`       // category metric averages or nil when unavailable
	LastUpdated         string           `json:"last_updated"`           // IST timestamp string of the latest server update
	Source              string           `json:"source"`                 // upstream data source (for example, "AMFI")
}

// DailyMetrics represents trailing return and risk metrics calculated for a fund in [FundDetail].
//
// Calculated metrics in DailyMetrics are reserved by mfnav.in and are not published by AMFI.
// You can read and quote them with attribution, but ask mfnav.in before bulk redistribution or
// commercial use.
// Metric keys that cannot be computed are omitted from JSON and decode as nil.
// Return, drawdown, volatility and VaR fields use decimal fractions where 0.1234 equals 12.34%.
// Ratio fields can hold large positive or negative values on low-risk funds.
type DailyMetrics struct {
	AsOfDate           string `json:"as_of_date"`          // NAV date for the metrics in YYYY-MM-DD format
	MethodologyVersion string `json:"methodology_version"` // version of the calculation rules

	CAGR1Y               *float64 `json:"cagr_1y"`                 // 1-year annualized return as a decimal fraction
	CAGR3Y               *float64 `json:"cagr_3y"`                 // 3-year annualized return as a decimal fraction
	CAGR5Y               *float64 `json:"cagr_5y"`                 // 5-year annualized return as a decimal fraction
	CAGR7Y               *float64 `json:"cagr_7y"`                 // 7-year annualized return as a decimal fraction
	CAGR10Y              *float64 `json:"cagr_10y"`                // 10-year annualized return as a decimal fraction
	CAGRInception        *float64 `json:"cagr_inception"`          // annualized return from first NAV (included with 9 months or more of history)
	CAGRInceptionUnder1Y *bool    `json:"cagr_inception_under_1y"` // true when CAGRInception uses 9 to 12 months of history

	AbsReturn1Y        *float64 `json:"abs_return_1y"`        // 1-year total return as a decimal fraction
	AbsReturn3Y        *float64 `json:"abs_return_3y"`        // 3-year total return as a decimal fraction
	AbsReturn5Y        *float64 `json:"abs_return_5y"`        // 5-year total return as a decimal fraction
	AbsReturn7Y        *float64 `json:"abs_return_7y"`        // 7-year total return as a decimal fraction
	AbsReturn10Y       *float64 `json:"abs_return_10y"`       // 10-year total return as a decimal fraction
	AbsReturnInception *float64 `json:"abs_return_inception"` // total return from first NAV (included with 30 or more NAVs)

	MaxDD1Y  *float64 `json:"max_dd_1y"`  // 1-year maximum drawdown as a negative decimal fraction
	MaxDD3Y  *float64 `json:"max_dd_3y"`  // 3-year maximum drawdown as a negative decimal fraction
	MaxDD5Y  *float64 `json:"max_dd_5y"`  // 5-year maximum drawdown as a negative decimal fraction
	MaxDD7Y  *float64 `json:"max_dd_7y"`  // 7-year maximum drawdown as a negative decimal fraction
	MaxDD10Y *float64 `json:"max_dd_10y"` // 10-year maximum drawdown as a negative decimal fraction

	DDDuration1Y  *int `json:"dd_duration_1y"`  // calendar days from peak to low of 1-year drawdown
	DDDuration3Y  *int `json:"dd_duration_3y"`  // calendar days from peak to low of 3-year drawdown
	DDDuration5Y  *int `json:"dd_duration_5y"`  // calendar days from peak to low of 5-year drawdown
	DDDuration7Y  *int `json:"dd_duration_7y"`  // calendar days from peak to low of 7-year drawdown
	DDDuration10Y *int `json:"dd_duration_10y"` // calendar days from peak to low of 10-year drawdown

	Vol1Y  *float64 `json:"vol_1y"`  // 1-year annualized volatility as a decimal fraction
	Vol3Y  *float64 `json:"vol_3y"`  // 3-year annualized volatility as a decimal fraction
	Vol5Y  *float64 `json:"vol_5y"`  // 5-year annualized volatility as a decimal fraction
	Vol7Y  *float64 `json:"vol_7y"`  // 7-year annualized volatility as a decimal fraction
	Vol10Y *float64 `json:"vol_10y"` // 10-year annualized volatility as a decimal fraction

	DownsideDev1Y  *float64 `json:"downside_dev_1y"`  // 1-year downside deviation (annualized) as a decimal fraction
	DownsideDev3Y  *float64 `json:"downside_dev_3y"`  // 3-year downside deviation (annualized) as a decimal fraction
	DownsideDev5Y  *float64 `json:"downside_dev_5y"`  // 5-year downside deviation (annualized) as a decimal fraction
	DownsideDev7Y  *float64 `json:"downside_dev_7y"`  // 7-year downside deviation (annualized) as a decimal fraction
	DownsideDev10Y *float64 `json:"downside_dev_10y"` // 10-year downside deviation (annualized) as a decimal fraction

	Sharpe1Y  *float64 `json:"sharpe_1y"`  // 1-year Sharpe ratio
	Sharpe3Y  *float64 `json:"sharpe_3y"`  // 3-year Sharpe ratio
	Sharpe5Y  *float64 `json:"sharpe_5y"`  // 5-year Sharpe ratio
	Sharpe7Y  *float64 `json:"sharpe_7y"`  // 7-year Sharpe ratio
	Sharpe10Y *float64 `json:"sharpe_10y"` // 10-year Sharpe ratio

	Sortino1Y  *float64 `json:"sortino_1y"`  // 1-year Sortino ratio
	Sortino3Y  *float64 `json:"sortino_3y"`  // 3-year Sortino ratio
	Sortino5Y  *float64 `json:"sortino_5y"`  // 5-year Sortino ratio
	Sortino7Y  *float64 `json:"sortino_7y"`  // 7-year Sortino ratio
	Sortino10Y *float64 `json:"sortino_10y"` // 10-year Sortino ratio

	Calmar1Y  *float64 `json:"calmar_1y"`  // 1-year Calmar ratio
	Calmar3Y  *float64 `json:"calmar_3y"`  // 3-year Calmar ratio
	Calmar5Y  *float64 `json:"calmar_5y"`  // 5-year Calmar ratio
	Calmar7Y  *float64 `json:"calmar_7y"`  // 7-year Calmar ratio
	Calmar10Y *float64 `json:"calmar_10y"` // 10-year Calmar ratio

	VaR95Pct1Y  *float64 `json:"var_95_1y"`  // 1-day 95% VaR over 1 year as a decimal fraction
	VaR95Pct3Y  *float64 `json:"var_95_3y"`  // 1-day 95% VaR over 3 years as a decimal fraction
	VaR95Pct5Y  *float64 `json:"var_95_5y"`  // 1-day 95% VaR over 5 years as a decimal fraction
	VaR95Pct7Y  *float64 `json:"var_95_7y"`  // 1-day 95% VaR over 7 years as a decimal fraction
	VaR95Pct10Y *float64 `json:"var_95_10y"` // 1-day 95% VaR over 10 years as a decimal fraction

	CVaR95Pct1Y  *float64 `json:"cvar_95_1y"`  // 1-day 95% CVaR over 1 year as a decimal fraction
	CVaR95Pct3Y  *float64 `json:"cvar_95_3y"`  // 1-day 95% CVaR over 3 years as a decimal fraction
	CVaR95Pct5Y  *float64 `json:"cvar_95_5y"`  // 1-day 95% CVaR over 5 years as a decimal fraction
	CVaR95Pct7Y  *float64 `json:"cvar_95_7y"`  // 1-day 95% CVaR over 7 years as a decimal fraction
	CVaR95Pct10Y *float64 `json:"cvar_95_10y"` // 1-day 95% CVaR over 10 years as a decimal fraction

	Skewness1Y  *float64 `json:"skewness_1y"`  // 1-year bias-corrected skewness of daily returns
	Skewness3Y  *float64 `json:"skewness_3y"`  // 3-year bias-corrected skewness of daily returns
	Skewness5Y  *float64 `json:"skewness_5y"`  // 5-year bias-corrected skewness of daily returns
	Skewness7Y  *float64 `json:"skewness_7y"`  // 7-year bias-corrected skewness of daily returns
	Skewness10Y *float64 `json:"skewness_10y"` // 10-year bias-corrected skewness of daily returns

	Kurtosis1Y  *float64 `json:"kurtosis_1y"`  // 1-year excess kurtosis (bias-corrected) of daily returns
	Kurtosis3Y  *float64 `json:"kurtosis_3y"`  // 3-year excess kurtosis (bias-corrected) of daily returns
	Kurtosis5Y  *float64 `json:"kurtosis_5y"`  // 5-year excess kurtosis (bias-corrected) of daily returns
	Kurtosis7Y  *float64 `json:"kurtosis_7y"`  // 7-year excess kurtosis (bias-corrected) of daily returns
	Kurtosis10Y *float64 `json:"kurtosis_10y"` // 10-year excess kurtosis (bias-corrected) of daily returns
}

// NOTE:
// CategoryMetrics.Metrics uses a typed struct for dot notation.
// If upstream backfills new metric families, switch Metrics to map[string]CategoryStat
// or add a separate map field with custom UnmarshalJSON.
// Review if needed at a later date.

// CategoryMetrics represents SEBI sub-category benchmark averages embedded in [FundDetail].
//
// Calculated metrics in CategoryMetrics are reserved by mfnav.in on the same terms as [DailyMetrics].
// Category averages cover returns, drawdown, volatility and risk-adjusted ratios, excluding
// tail-risk metrics.
// AsOfDate is never more than 7 days earlier than [DailyMetrics.AsOfDate].
// Historical averages use current active category constituents and omit keys with zero contributing
// funds.
type CategoryMetrics struct {
	Category    string              `json:"category"`     // SEBI category name
	SubCategory *string             `json:"sub_category"` // SEBI sub-category name or nil when none exists
	PlanType    string              `json:"plan_type"`    // plan type ("Direct", "Regular" or "Unknown")
	AsOfDate    string              `json:"as_of_date"`   // category average date in YYYY-MM-DD format
	NFunds      int                 `json:"n_funds"`      // funds in the category with a NAV on AsOfDate
	Metrics     CategoryMetricStats `json:"metrics"`      // per-metric category statistics
}

// CategoryMetricStats holds peer-group statistics for each metric in [CategoryMetrics].
// The API omits keys with zero funds in a window, so those pointer fields decode as nil.
type CategoryMetricStats struct {
	CAGR1Y  *CategoryStat `json:"cagr_1y"`  // CAGR stats over 1 year
	CAGR3Y  *CategoryStat `json:"cagr_3y"`  // CAGR stats over 3 years
	CAGR5Y  *CategoryStat `json:"cagr_5y"`  // CAGR stats over 5 years
	CAGR7Y  *CategoryStat `json:"cagr_7y"`  // CAGR stats over 7 years
	CAGR10Y *CategoryStat `json:"cagr_10y"` // CAGR stats over 10 years

	AbsReturn1Y  *CategoryStat `json:"abs_return_1y"`  // total return stats over 1 year
	AbsReturn3Y  *CategoryStat `json:"abs_return_3y"`  // total return stats over 3 years
	AbsReturn5Y  *CategoryStat `json:"abs_return_5y"`  // total return stats over 5 years
	AbsReturn7Y  *CategoryStat `json:"abs_return_7y"`  // total return stats over 7 years
	AbsReturn10Y *CategoryStat `json:"abs_return_10y"` // total return stats over 10 years

	MaxDD1Y  *CategoryStat `json:"max_dd_1y"`  // max drawdown stats over 1 year
	MaxDD3Y  *CategoryStat `json:"max_dd_3y"`  // max drawdown stats over 3 years
	MaxDD5Y  *CategoryStat `json:"max_dd_5y"`  // max drawdown stats over 5 years
	MaxDD7Y  *CategoryStat `json:"max_dd_7y"`  // max drawdown stats over 7 years
	MaxDD10Y *CategoryStat `json:"max_dd_10y"` // max drawdown stats over 10 years

	Vol1Y  *CategoryStat `json:"vol_1y"`  // annualized volatility stats over 1 year
	Vol3Y  *CategoryStat `json:"vol_3y"`  // annualized volatility stats over 3 years
	Vol5Y  *CategoryStat `json:"vol_5y"`  // annualized volatility stats over 5 years
	Vol7Y  *CategoryStat `json:"vol_7y"`  // annualized volatility stats over 7 years
	Vol10Y *CategoryStat `json:"vol_10y"` // annualized volatility stats over 10 years

	DownsideDev1Y  *CategoryStat `json:"downside_dev_1y"`  // downside deviation stats over 1 year
	DownsideDev3Y  *CategoryStat `json:"downside_dev_3y"`  // downside deviation stats over 3 years
	DownsideDev5Y  *CategoryStat `json:"downside_dev_5y"`  // downside deviation stats over 5 years
	DownsideDev7Y  *CategoryStat `json:"downside_dev_7y"`  // downside deviation stats over 7 years
	DownsideDev10Y *CategoryStat `json:"downside_dev_10y"` // downside deviation stats over 10 years

	Sharpe1Y  *CategoryStat `json:"sharpe_1y"`  // Sharpe ratio stats over 1 year
	Sharpe3Y  *CategoryStat `json:"sharpe_3y"`  // Sharpe ratio stats over 3 years
	Sharpe5Y  *CategoryStat `json:"sharpe_5y"`  // Sharpe ratio stats over 5 years
	Sharpe7Y  *CategoryStat `json:"sharpe_7y"`  // Sharpe ratio stats over 7 years
	Sharpe10Y *CategoryStat `json:"sharpe_10y"` // Sharpe ratio stats over 10 years

	Sortino1Y  *CategoryStat `json:"sortino_1y"`  // Sortino ratio stats over 1 year
	Sortino3Y  *CategoryStat `json:"sortino_3y"`  // Sortino ratio stats over 3 years
	Sortino5Y  *CategoryStat `json:"sortino_5y"`  // Sortino ratio stats over 5 years
	Sortino7Y  *CategoryStat `json:"sortino_7y"`  // Sortino ratio stats over 7 years
	Sortino10Y *CategoryStat `json:"sortino_10y"` // Sortino ratio stats over 10 years

	Calmar1Y  *CategoryStat `json:"calmar_1y"`  // Calmar ratio stats over 1 year
	Calmar3Y  *CategoryStat `json:"calmar_3y"`  // Calmar ratio stats over 3 years
	Calmar5Y  *CategoryStat `json:"calmar_5y"`  // Calmar ratio stats over 5 years
	Calmar7Y  *CategoryStat `json:"calmar_7y"`  // Calmar ratio stats over 7 years
	Calmar10Y *CategoryStat `json:"calmar_10y"` // Calmar ratio stats over 10 years
}

// CategoryStat represents peer-group summary statistics for one metric in [CategoryMetricStats].
type CategoryStat struct {
	N      int     `json:"n"`      // number of funds in this metric
	Mean   float64 `json:"mean"`   // arithmetic mean across funds
	Median float64 `json:"median"` // median across funds
	Enough bool    `json:"enough"` // true when N is 10 or more
}
