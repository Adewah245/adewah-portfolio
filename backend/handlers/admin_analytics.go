package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"adewah-portfolio/backend/model"
)

func (api *API) AdminAnalyticsOverview(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) || !api.requireAnalytics(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	report, err := api.analytics.AnalyticsOverview(ctx)
	if err != nil {
		api.logger.Error("read analytics overview", "error", err)
		WriteError(w, http.StatusInternalServerError, "analytics_unavailable", "Analytics overview could not be loaded.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, report)
}

func (api *API) AdminAnalyticsVisitors(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) || !api.requireAnalytics(w) {
		return
	}
	days, err := analyticsDays(r)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_range", "Days must be between 1 and 365.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	report, err := api.analytics.VisitorAnalytics(ctx, days)
	if err != nil {
		api.logger.Error("read visitor analytics", "error", err)
		WriteError(w, http.StatusInternalServerError, "analytics_unavailable", "Visitor analytics could not be loaded.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, report)
}

func (api *API) AdminAnalyticsProjects(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) || !api.requireAnalytics(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	reports, err := api.analytics.ProjectAnalyticsList(ctx)
	if err != nil {
		api.logger.Error("read project analytics", "error", err)
		WriteError(w, http.StatusInternalServerError, "analytics_unavailable", "Project analytics could not be loaded.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, reports)
}

func (api *API) AdminAnalyticsUsers(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) || !api.requireAnalytics(w) {
		return
	}
	days, err := analyticsDays(r)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_range", "Days must be between 1 and 365.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	report, err := api.analytics.UserAnalytics(ctx, days)
	if err != nil {
		api.logger.Error("read user analytics", "error", err)
		WriteError(w, http.StatusInternalServerError, "analytics_unavailable", "User analytics could not be loaded.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, report)
}

func (api *API) AdminAnalyticsProject(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) || !api.requireAnalytics(w) {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/analytics/projects/")
	if id == "" || strings.Contains(id, "/") {
		WriteError(w, http.StatusNotFound, "not_found", "Project analytics were not found.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	report, err := api.analytics.ProjectAnalytics(ctx, id)
	if err == model.ErrNotFound {
		WriteError(w, http.StatusNotFound, "not_found", "Project analytics were not found.")
		return
	}
	if err != nil {
		api.logger.Error("read individual project analytics", "error", err)
		WriteError(w, http.StatusInternalServerError, "analytics_unavailable", "Project analytics could not be loaded.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, report)
}

func (api *API) requireAnalytics(w http.ResponseWriter) bool {
	if api.analytics == nil {
		WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "Analytics are unavailable.")
		return false
	}
	return true
}

func getOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet {
		return true
	}
	w.Header().Set("Allow", "GET")
	WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET for this endpoint.")
	return false
}

func analyticsDays(r *http.Request) (int, error) {
	value := r.URL.Query().Get("days")
	if value == "" {
		return 30, nil
	}
	days, err := strconv.Atoi(value)
	if err != nil || days < 1 || days > 365 {
		return 0, strconv.ErrSyntax
	}
	return days, nil
}
