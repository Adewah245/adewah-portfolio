package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"adewah-portfolio/backend/model"
)

func (c *Client) AnalyticsOverview(ctx context.Context) (model.AnalyticsOverview, error) {
	var report model.AnalyticsOverview
	queries := []struct {
		query string
		dest  *int64
	}{
		{`SELECT count(DISTINCT visitor_hash) FROM visitor_daily_uniques WHERE scope = 'portfolio'`, &report.PortfolioVisitors},
		{`SELECT COALESCE(sum(value), 0) FROM analytics_daily_aggregates WHERE metric = 'portfolio_page_views'`, &report.PortfolioPageViews},
		{`SELECT count(*) FROM project_visitors`, &report.ProjectVisitors},
		{`SELECT COALESCE(sum(value), 0) FROM analytics_daily_aggregates WHERE metric = 'project_card_views'`, &report.ProjectCardViews},
		{`SELECT COALESCE(sum(value), 0) FROM analytics_daily_aggregates WHERE metric = 'outbound_clicks'`, &report.OutboundClicks},
		{`SELECT COALESCE(sum(value), 0) FROM analytics_daily_aggregates WHERE metric = 'application_visits'`, &report.ApplicationVisits},
		{`SELECT count(*) FROM user_registration_events`, &report.ProjectAccounts},
		{`
			SELECT count(DISTINCT (project_id, user_ref_hash))
			FROM active_user_days
			WHERE activity_day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 29
		`, &report.ActiveProjectAccounts},
		{`SELECT count(*) FROM projects WHERE integration_status = 'active'`, &report.IntegratedProjects},
		{`SELECT count(*) FROM projects`, &report.TotalProjects},
	}
	for _, query := range queries {
		if err := c.db.QueryRowContext(ctx, query.query).Scan(query.dest); err != nil {
			return model.AnalyticsOverview{}, fmt.Errorf("read analytics overview: %w", err)
		}
	}

	var linkedAccounts, uniquePeople int64
	if err := c.db.QueryRowContext(ctx, `
		SELECT count(DISTINCT (project_id, user_ref_hash)), count(DISTINCT identity_ref_hash)
		FROM cross_project_identity_links
	`).Scan(&linkedAccounts, &uniquePeople); err != nil {
		return model.AnalyticsOverview{}, fmt.Errorf("read cross-project identity coverage: %w", err)
	}
	if report.ProjectAccounts > 0 {
		report.IdentityCoverage = float64(linkedAccounts) / float64(report.ProjectAccounts)
	}
	if uniquePeople > 0 {
		report.UniquePeople = &uniquePeople
	}
	return report, nil
}

func (c *Client) ProjectAnalytics(ctx context.Context, id string) (model.ProjectAnalytics, error) {
	project, err := c.GetProject(ctx, id)
	if err != nil {
		return model.ProjectAnalytics{}, err
	}
	report := model.ProjectAnalytics{Project: project}
	for _, metric := range []struct {
		name string
		dest *int64
	}{
		{name: "project_card_views", dest: &report.PortfolioCardViews},
		{name: "outbound_clicks", dest: &report.OutboundClicks},
	} {
		if err := c.db.QueryRowContext(ctx, `
			SELECT COALESCE(sum(value), 0)
			FROM analytics_daily_aggregates WHERE scope_id = $1 AND metric = $2
		`, id, metric.name).Scan(metric.dest); err != nil {
			return model.ProjectAnalytics{}, fmt.Errorf("read project %s: %w", metric.name, err)
		}
	}
	if project.IntegrationStatus != "active" {
		return report, nil
	}

	report.ApplicationVisits = new(int64)
	report.UniqueApplicationVisitors = new(int64)
	report.RegisteredAccounts = new(int64)
	report.DAU, report.WAU, report.MAU = new(int64), new(int64), new(int64)
	queries := []struct {
		query string
		dest  *int64
	}{
		{`
			SELECT count(*) FROM visitor_events
			WHERE project_id = $1 AND event_type = 'application_visit'
		`, report.ApplicationVisits},
		{`
			SELECT count(DISTINCT project_visitor_hash) FROM visitor_events
			WHERE project_id = $1 AND event_type = 'application_visit'
		`, report.UniqueApplicationVisitors},
		{`SELECT count(*) FROM user_registration_events WHERE project_id = $1`, report.RegisteredAccounts},
		{`
			SELECT count(DISTINCT user_ref_hash) FROM active_user_days
			WHERE project_id = $1 AND activity_day = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date
		`, report.DAU},
		{`
			SELECT count(DISTINCT user_ref_hash) FROM active_user_days
			WHERE project_id = $1 AND activity_day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 6
		`, report.WAU},
		{`
			SELECT count(DISTINCT user_ref_hash) FROM active_user_days
			WHERE project_id = $1 AND activity_day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 29
		`, report.MAU},
	}
	for _, query := range queries {
		if err := c.db.QueryRowContext(ctx, query.query, id).Scan(query.dest); err != nil {
			return model.ProjectAnalytics{}, fmt.Errorf("read project user analytics: %w", err)
		}
	}
	return report, nil
}

func (c *Client) ProjectAnalyticsList(ctx context.Context) ([]model.ProjectAnalytics, error) {
	projects, err := c.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	reports := make([]model.ProjectAnalytics, 0, len(projects))
	for _, project := range projects {
		report, err := c.ProjectAnalytics(ctx, project.ID)
		if err != nil {
			return nil, err
		}
		reports = append(reports, report)
	}
	return reports, nil
}

func (c *Client) VisitorAnalytics(ctx context.Context, days int) (model.VisitorAnalytics, error) {
	if days < 1 || days > 365 {
		return model.VisitorAnalytics{}, fmt.Errorf("visitor analytics range must be 1-365 days")
	}
	start := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -(days - 1))
	daily := make(map[string]*model.DailyVisitorMetric, days)
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		daily[day] = &model.DailyVisitorMetric{Day: day}
	}

	rows, err := c.db.QueryContext(ctx, `
		SELECT day, metric, sum(value)
		FROM analytics_daily_aggregates
		WHERE day >= $1::date AND metric IN (
			'portfolio_page_views', 'new_visitors', 'returning_visitors',
			'project_card_views', 'outbound_clicks', 'application_visits'
		)
		GROUP BY day, metric
	`, start)
	if err != nil {
		return model.VisitorAnalytics{}, fmt.Errorf("read daily visitor metrics: %w", err)
	}
	for rows.Next() {
		var day time.Time
		var metric string
		var value int64
		if err := rows.Scan(&day, &metric, &value); err != nil {
			rows.Close()
			return model.VisitorAnalytics{}, fmt.Errorf("scan daily visitor metric: %w", err)
		}
		entry := daily[day.Format("2006-01-02")]
		if entry == nil {
			continue
		}
		switch metric {
		case "portfolio_page_views":
			entry.PortfolioPageViews = value
		case "new_visitors":
			entry.NewVisitors = value
		case "returning_visitors":
			entry.ReturningVisitors = value
		case "project_card_views":
			entry.ProjectCardViews = value
		case "outbound_clicks":
			entry.OutboundClicks = value
		case "application_visits":
			entry.ApplicationVisits = value
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return model.VisitorAnalytics{}, fmt.Errorf("iterate daily visitor metrics: %w", err)
	}
	if err := rows.Close(); err != nil {
		return model.VisitorAnalytics{}, fmt.Errorf("close daily visitor metrics: %w", err)
	}

	rows, err = c.db.QueryContext(ctx, `
		SELECT day, count(*) FROM visitor_daily_uniques
		WHERE scope = 'portfolio' AND day >= $1::date GROUP BY day
	`, start)
	if err != nil {
		return model.VisitorAnalytics{}, fmt.Errorf("read daily unique visitors: %w", err)
	}
	for rows.Next() {
		var day time.Time
		var count int64
		if err := rows.Scan(&day, &count); err != nil {
			rows.Close()
			return model.VisitorAnalytics{}, fmt.Errorf("scan daily unique visitors: %w", err)
		}
		if entry := daily[day.Format("2006-01-02")]; entry != nil {
			entry.PortfolioUniqueVisitors = count
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return model.VisitorAnalytics{}, fmt.Errorf("iterate daily unique visitors: %w", err)
	}
	if err := rows.Close(); err != nil {
		return model.VisitorAnalytics{}, fmt.Errorf("close daily unique visitors: %w", err)
	}

	report := model.VisitorAnalytics{
		Daily:         make([]model.DailyVisitorMetric, 0, days),
		CountryStatus: "unavailable",
		Countries:     []model.AnalyticsBreakdown{},
	}
	report.Last7Days, err = c.trafficSummary(ctx, 7)
	if err != nil {
		return model.VisitorAnalytics{}, err
	}
	report.Last30Days, err = c.trafficSummary(ctx, 30)
	if err != nil {
		return model.VisitorAnalytics{}, err
	}
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		report.Daily = append(report.Daily, *daily[day])
	}
	report.Referrals, err = c.breakdown(ctx, start, "referrals")
	if err != nil {
		return model.VisitorAnalytics{}, err
	}
	report.Devices, err = c.breakdown(ctx, start, "devices")
	if err != nil {
		return model.VisitorAnalytics{}, err
	}
	report.Browsers, err = c.breakdown(ctx, start, "browsers")
	if err != nil {
		return model.VisitorAnalytics{}, err
	}
	return report, nil
}

func (c *Client) trafficSummary(ctx context.Context, days int) (model.TrafficSummary, error) {
	start := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -(days - 1))
	var summary model.TrafficSummary
	rows, err := c.db.QueryContext(ctx, `
		SELECT metric, COALESCE(sum(value), 0)
		FROM analytics_daily_aggregates
		WHERE day >= $1::date AND metric IN (
			'portfolio_page_views', 'project_card_views', 'outbound_clicks', 'application_visits'
		)
		GROUP BY metric
	`, start)
	if err != nil {
		return model.TrafficSummary{}, fmt.Errorf("read %d-day traffic summary: %w", days, err)
	}
	for rows.Next() {
		var metric string
		var value int64
		if err := rows.Scan(&metric, &value); err != nil {
			rows.Close()
			return model.TrafficSummary{}, fmt.Errorf("scan %d-day traffic summary: %w", days, err)
		}
		switch metric {
		case "portfolio_page_views":
			summary.PortfolioPageViews = value
		case "project_card_views":
			summary.ProjectCardViews = value
		case "outbound_clicks":
			summary.OutboundClicks = value
		case "application_visits":
			summary.ApplicationVisits = value
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return model.TrafficSummary{}, fmt.Errorf("iterate %d-day traffic summary: %w", days, err)
	}
	if err := rows.Close(); err != nil {
		return model.TrafficSummary{}, fmt.Errorf("close %d-day traffic summary: %w", days, err)
	}
	if err := c.db.QueryRowContext(ctx, `
		SELECT count(DISTINCT visitor_hash) FROM visitor_daily_uniques
		WHERE scope = 'portfolio' AND day >= $1::date
	`, start).Scan(&summary.UniqueVisitors); err != nil {
		return model.TrafficSummary{}, fmt.Errorf("read %d-day unique visitors: %w", days, err)
	}
	return summary, nil
}

func (c *Client) UserAnalytics(ctx context.Context, days int) (model.UserAnalytics, error) {
	if days < 1 || days > 365 {
		return model.UserAnalytics{}, fmt.Errorf("user analytics range must be 1-365 days")
	}
	start := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -(days - 1))
	daily := make(map[string]*model.DailyUserMetric, days)
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		daily[day] = &model.DailyUserMetric{Day: day}
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT (registered_at AT TIME ZONE 'UTC')::date, count(*) FROM user_registration_events
		WHERE registered_at >= ($1::date AT TIME ZONE 'UTC')
		GROUP BY (registered_at AT TIME ZONE 'UTC')::date
	`, start)
	if err != nil {
		return model.UserAnalytics{}, fmt.Errorf("read registration trend: %w", err)
	}
	if err := scanDailyCounts(rows, func(day time.Time, count int64) {
		if entry := daily[day.Format("2006-01-02")]; entry != nil {
			entry.Registrations = count
		}
	}); err != nil {
		return model.UserAnalytics{}, fmt.Errorf("scan registration trend: %w", err)
	}
	rows, err = c.db.QueryContext(ctx, `
		SELECT activity_day, count(DISTINCT (project_id, user_ref_hash))
		FROM active_user_days WHERE activity_day >= $1::date GROUP BY activity_day
	`, start)
	if err != nil {
		return model.UserAnalytics{}, fmt.Errorf("read active-user trend: %w", err)
	}
	if err := scanDailyCounts(rows, func(day time.Time, count int64) {
		if entry := daily[day.Format("2006-01-02")]; entry != nil {
			entry.ActiveUsers = count
		}
	}); err != nil {
		return model.UserAnalytics{}, fmt.Errorf("scan active-user trend: %w", err)
	}

	report := model.UserAnalytics{Daily: make([]model.DailyUserMetric, 0, days)}
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		report.Daily = append(report.Daily, *daily[day])
	}
	if err := c.db.QueryRowContext(ctx, `SELECT count(*) FROM user_registration_events`).Scan(&report.ProjectAccounts); err != nil {
		return model.UserAnalytics{}, fmt.Errorf("read project account total: %w", err)
	}
	for _, query := range []struct {
		days int
		dest *int64
	}{
		{1, &report.DAU},
		{7, &report.WAU},
		{30, &report.MAU},
	} {
		if err := c.db.QueryRowContext(ctx, `
			SELECT count(DISTINCT (project_id, user_ref_hash)) FROM active_user_days
			WHERE activity_day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - $1::integer + 1
		`, query.days).Scan(query.dest); err != nil {
			return model.UserAnalytics{}, fmt.Errorf("read active-user summary: %w", err)
		}
	}
	var linkedAccounts, uniquePeople int64
	if err := c.db.QueryRowContext(ctx, `
		SELECT count(DISTINCT (project_id, user_ref_hash)), count(DISTINCT identity_ref_hash)
		FROM cross_project_identity_links
	`).Scan(&linkedAccounts, &uniquePeople); err != nil {
		return model.UserAnalytics{}, fmt.Errorf("read cross-project identity coverage: %w", err)
	}
	if report.ProjectAccounts > 0 {
		report.IdentityMatchingCoverage = float64(linkedAccounts) / float64(report.ProjectAccounts)
	}
	if uniquePeople > 0 {
		report.UniquePeople = &uniquePeople
	}
	return report, nil
}

func (c *Client) breakdown(ctx context.Context, start time.Time, metric string) ([]model.AnalyticsBreakdown, error) {
	rows, err := c.db.QueryContext(ctx, `
		SELECT dimension_value, sum(value)
		FROM analytics_daily_aggregates
		WHERE metric = $1 AND day >= $2::date
		GROUP BY dimension_value ORDER BY sum(value) DESC LIMIT 10
	`, metric, start)
	if err != nil {
		return nil, fmt.Errorf("read analytics %s breakdown: %w", metric, err)
	}
	defer rows.Close()
	results := make([]model.AnalyticsBreakdown, 0)
	for rows.Next() {
		var item model.AnalyticsBreakdown
		if err := rows.Scan(&item.Name, &item.Count); err != nil {
			return nil, fmt.Errorf("scan analytics %s breakdown: %w", metric, err)
		}
		results = append(results, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate analytics %s breakdown: %w", metric, err)
	}
	return results, nil
}

func scanDailyCounts(rows *sql.Rows, assign func(time.Time, int64)) error {
	defer rows.Close()
	for rows.Next() {
		var day time.Time
		var count int64
		if err := rows.Scan(&day, &count); err != nil {
			return err
		}
		assign(day, count)
	}
	return rows.Err()
}
