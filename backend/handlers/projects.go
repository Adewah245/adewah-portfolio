package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"adewah-portfolio/backend/model"
)

const projectRequestTimeout = 5 * time.Second

func (api *API) ListProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET for this endpoint.")
		return
	}

	if api.projects == nil {
		WriteError(w, http.StatusServiceUnavailable, "projects_unavailable", "Project data is temporarily unavailable.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), projectRequestTimeout)
	defer cancel()
	projects, err := api.projects.ListProjects(ctx)
	if err != nil {
		api.logger.Error("list projects", "error", err)
		WriteError(w, http.StatusInternalServerError, "projects_unavailable", "Project data is temporarily unavailable.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, projects)
}

func (api *API) GetProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET for this endpoint.")
		return
	}

	if api.projects == nil {
		WriteError(w, http.StatusServiceUnavailable, "projects_unavailable", "Project data is temporarily unavailable.")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/projects/")
	if id == "" || strings.Contains(id, "/") {
		WriteError(w, http.StatusNotFound, "not_found", "Project not found.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), projectRequestTimeout)
	defer cancel()
	project, err := api.projects.GetProject(ctx, id)
	if errors.Is(err, model.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "Project not found.")
		return
	}
	if err != nil {
		api.logger.Error("get project", "error", err)
		WriteError(w, http.StatusInternalServerError, "projects_unavailable", "Project data is temporarily unavailable.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, project)
}
