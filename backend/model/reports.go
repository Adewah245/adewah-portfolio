package model

type AnalyticsOverview struct {
	PortfolioVisitors     int64   `json:"portfolioVisitors"`
	PortfolioPageViews    int64   `json:"portfolioPageViews"`
	ProjectVisitors       int64   `json:"projectVisitors"`
	ProjectCardViews      int64   `json:"projectCardViews"`
	OutboundClicks        int64   `json:"outboundClicks"`
	ApplicationVisits     int64   `json:"applicationVisits"`
	ProjectAccounts       int64   `json:"projectAccounts"`
	ActiveProjectAccounts int64   `json:"activeProjectAccounts"`
	UniquePeople          *int64  `json:"uniquePeople"`
	IdentityCoverage      float64 `json:"identityMatchingCoverage"`
	IntegratedProjects    int64   `json:"integratedProjects"`
	TotalProjects         int64   `json:"totalProjects"`
}

type ProjectAnalytics struct {
	Project                   Project `json:"project"`
	PortfolioCardViews        int64   `json:"portfolioCardViews"`
	OutboundClicks            int64   `json:"outboundClicks"`
	ApplicationVisits         *int64  `json:"applicationVisits"`
	UniqueApplicationVisitors *int64  `json:"uniqueApplicationVisitors"`
	RegisteredAccounts        *int64  `json:"registeredAccounts"`
	DAU                       *int64  `json:"dau"`
	WAU                       *int64  `json:"wau"`
	MAU                       *int64  `json:"mau"`
}

type DailyVisitorMetric struct {
	Day                     string `json:"day"`
	PortfolioPageViews      int64  `json:"portfolioPageViews"`
	PortfolioUniqueVisitors int64  `json:"portfolioUniqueVisitors"`
	NewVisitors             int64  `json:"newVisitors"`
	ReturningVisitors       int64  `json:"returningVisitors"`
	ProjectCardViews        int64  `json:"projectCardViews"`
	OutboundClicks          int64  `json:"outboundClicks"`
	ApplicationVisits       int64  `json:"applicationVisits"`
}

type AnalyticsBreakdown struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type TrafficSummary struct {
	PortfolioPageViews int64 `json:"portfolioPageViews"`
	UniqueVisitors     int64 `json:"uniqueVisitors"`
	ProjectCardViews   int64 `json:"projectCardViews"`
	OutboundClicks     int64 `json:"outboundClicks"`
	ApplicationVisits  int64 `json:"applicationVisits"`
}

type VisitorAnalytics struct {
	Daily         []DailyVisitorMetric `json:"daily"`
	Last7Days     TrafficSummary       `json:"last7Days"`
	Last30Days    TrafficSummary       `json:"last30Days"`
	Referrals     []AnalyticsBreakdown `json:"referrals"`
	Devices       []AnalyticsBreakdown `json:"devices"`
	Browsers      []AnalyticsBreakdown `json:"browsers"`
	Countries     []AnalyticsBreakdown `json:"countries"`
	CountryStatus string               `json:"countryStatus"`
}

type DailyUserMetric struct {
	Day           string `json:"day"`
	Registrations int64  `json:"registrations"`
	ActiveUsers   int64  `json:"activeUsers"`
}

type UserAnalytics struct {
	Daily                    []DailyUserMetric `json:"daily"`
	DAU                      int64             `json:"dau"`
	WAU                      int64             `json:"wau"`
	MAU                      int64             `json:"mau"`
	ProjectAccounts          int64             `json:"projectAccounts"`
	UniquePeople             *int64            `json:"uniquePeople"`
	IdentityMatchingCoverage float64           `json:"identityMatchingCoverage"`
}
