package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"adewah-portfolio/backend/model"
)

const (
	maxProjectBodyBytes = 16 * 1024
	projectIDPattern    = `^[a-z0-9][a-z0-9-]{1,63}$`
)

var projectIDRegexp = regexp.MustCompile(projectIDPattern)

func (api *API) AdminProjects(w http.ResponseWriter, r *http.Request) {
	if api.projects == nil {
		WriteError(w, http.StatusServiceUnavailable, "projects_unavailable", "Project management is unavailable.")
		return
	}
	if r.URL.Path == "/api/admin/projects" {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST to create a project.")
			return
		}
		api.createProject(w, r)
		return
	}

	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/projects/"), "/"), "/")
	if len(parts) == 0 || !projectIDRegexp.MatchString(parts[0]) {
		WriteError(w, http.StatusNotFound, "not_found", "Project management route not found.")
		return
	}
	switch {
	case len(parts) == 1 && r.Method == http.MethodPut:
		api.updateProject(w, r, parts[0])
	case len(parts) == 2 && parts[1] == "status" && r.Method == http.MethodPatch:
		api.updateProjectStatus(w, r, parts[0])
	case len(parts) == 2 && parts[1] == "tracking" && r.Method == http.MethodPatch:
		api.updateProjectTracking(w, r, parts[0])
	case len(parts) == 3 && parts[1] == "credentials" && parts[2] == "rotate" && r.Method == http.MethodPost:
		api.rotateProjectCredential(w, r, parts[0])
	default:
		WriteError(w, http.StatusNotFound, "not_found", "Project management route not found.")
	}
}

func (api *API) createProject(w http.ResponseWriter, r *http.Request) {
	var project model.Project
	if err := decodeStrictJSON(w, r, maxProjectBodyBytes, &project); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_project", "Send a valid project object.")
		return
	}
	if err := validateProject(project); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_project", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), projectRequestTimeout)
	defer cancel()
	if err := api.projects.CreateProject(ctx, project); err != nil {
		api.logger.Error("create project", "error", err)
		WriteError(w, http.StatusConflict, "project_conflict", "The project could not be created; check its ID and try again.")
		return
	}
	if err := api.writeAudit(ctx, r, "project.create", "project", project.ID, nil); err != nil {
		api.logger.Error("audit project creation", "error", err)
		WriteError(w, http.StatusInternalServerError, "audit_failed", "The project was created but the audit record could not be written.")
		return
	}
	w.Header().Set("Location", "/api/projects/"+url.PathEscape(project.ID))
	writeJSON(w, api.logger, http.StatusCreated, project)
}

func (api *API) updateProject(w http.ResponseWriter, r *http.Request, id string) {
	var project model.Project
	if err := decodeStrictJSON(w, r, maxProjectBodyBytes, &project); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_project", "Send a valid project object.")
		return
	}
	project.ID = id
	if err := validateProject(project); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_project", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), projectRequestTimeout)
	defer cancel()
	existing, err := api.projects.GetProject(ctx, id)
	if errors.Is(err, model.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "Project not found.")
		return
	}
	if err != nil {
		api.logger.Error("read project before update", "error", err)
		WriteError(w, http.StatusInternalServerError, "project_unavailable", "Project data is temporarily unavailable.")
		return
	}
	project.IntegrationStatus = existing.IntegrationStatus
	project.TrackingEnabled = existing.TrackingEnabled
	if err := api.projects.UpdateProject(ctx, project); err != nil {
		api.logger.Error("update project", "error", err)
		WriteError(w, http.StatusInternalServerError, "project_update_failed", "The project could not be updated.")
		return
	}
	if err := api.writeAudit(ctx, r, "project.update", "project", id, nil); err != nil {
		api.logger.Error("audit project update", "error", err)
		WriteError(w, http.StatusInternalServerError, "audit_failed", "The project was updated but the audit record could not be written.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, project)
}

func (api *API) updateProjectStatus(w http.ResponseWriter, r *http.Request, id string) {
	var request struct {
		DeploymentStatus string `json:"deploymentStatus"`
	}
	if err := decodeStrictJSON(w, r, 1024, &request); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_status", "Send a valid deployment status.")
		return
	}
	if request.DeploymentStatus != "deployed" && request.DeploymentStatus != "not_deployed" {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_status", "Deployment status must be deployed or not_deployed.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), projectRequestTimeout)
	defer cancel()
	if err := api.projects.SetDeploymentStatus(ctx, id, request.DeploymentStatus); errors.Is(err, model.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "Project not found.")
		return
	} else if err != nil {
		api.logger.Error("set project deployment status", "error", err)
		WriteError(w, http.StatusInternalServerError, "project_update_failed", "Project status could not be updated.")
		return
	}
	if err := api.writeAudit(ctx, r, "project.status", "project", id, map[string]string{"deploymentStatus": request.DeploymentStatus}); err != nil {
		api.logger.Error("audit project status change", "error", err)
		WriteError(w, http.StatusInternalServerError, "audit_failed", "Project status changed but the audit record could not be written.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, map[string]string{"deploymentStatus": request.DeploymentStatus})
}

func (api *API) updateProjectTracking(w http.ResponseWriter, r *http.Request, id string) {
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeStrictJSON(w, r, 1024, &request); err != nil || request.Enabled == nil {
		WriteError(w, http.StatusBadRequest, "invalid_tracking_state", "Send an enabled boolean.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), projectRequestTimeout)
	defer cancel()
	if err := api.projects.SetTrackingEnabled(ctx, id, *request.Enabled); errors.Is(err, model.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "Project not found.")
		return
	} else if err != nil {
		api.logger.Error("set project tracking state", "error", err)
		WriteError(w, http.StatusInternalServerError, "project_update_failed", "Project tracking state could not be updated.")
		return
	}
	if err := api.writeAudit(ctx, r, "project.tracking", "project", id, map[string]bool{"enabled": *request.Enabled}); err != nil {
		api.logger.Error("audit project tracking change", "error", err)
		WriteError(w, http.StatusInternalServerError, "audit_failed", "Tracking state changed but the audit record could not be written.")
		return
	}
	writeJSON(w, api.logger, http.StatusOK, map[string]bool{"enabled": *request.Enabled})
}

func (api *API) rotateProjectCredential(w http.ResponseWriter, r *http.Request, id string) {
	if api.credentials == nil {
		WriteError(w, http.StatusServiceUnavailable, "credentials_unavailable", "Project credentials are unavailable.")
		return
	}
	keyID, err := randomToken(16)
	if err != nil {
		api.logger.Error("generate project key ID", "error", err)
		WriteError(w, http.StatusInternalServerError, "credential_generation_failed", "Project credentials could not be generated.")
		return
	}
	secret, err := randomToken(32)
	if err != nil {
		api.logger.Error("generate project secret", "error", err)
		WriteError(w, http.StatusInternalServerError, "credential_generation_failed", "Project credentials could not be generated.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), projectRequestTimeout)
	defer cancel()
	if err := api.credentials.RotateProjectCredential(ctx, id, keyID, hashToken(secret)); errors.Is(err, model.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "Project not found.")
		return
	} else if err != nil {
		api.logger.Error("rotate project credential", "error", err)
		WriteError(w, http.StatusInternalServerError, "credential_generation_failed", "Project credentials could not be generated.")
		return
	}
	if err := api.writeAudit(ctx, r, "project.credential.rotate", "project", id, map[string]string{"keyId": keyID}); err != nil {
		api.logger.Error("audit project credential rotation", "error", err)
		WriteError(w, http.StatusInternalServerError, "audit_failed", "Credential rotation completed but the audit record could not be written.")
		return
	}
	writeJSON(w, api.logger, http.StatusCreated, map[string]string{
		"credential": keyID + "." + secret,
		"warning":    "Copy this credential now; it will not be shown again.",
	})
}

func (api *API) writeAudit(ctx context.Context, r *http.Request, action, targetType, targetID string, metadata any) error {
	session, ok := adminSessionFromContext(r.Context())
	if !ok || api.admin == nil {
		return fmt.Errorf("administrator context is missing")
	}
	return api.admin.WriteAuditLog(ctx, session.ID, action, targetType, targetID, metadata)
}

func validateProject(project model.Project) error {
	if !projectIDRegexp.MatchString(project.ID) {
		return fmt.Errorf("project ID must use 2-64 lowercase letters, digits, or hyphens")
	}
	if project.Title == "" || utf8.RuneCountInString(project.Title) > 120 {
		return fmt.Errorf("project title is required and must be 120 characters or fewer")
	}
	if project.Description == "" || utf8.RuneCountInString(project.Description) > 2000 {
		return fmt.Errorf("project description is required and must be 2000 characters or fewer")
	}
	if project.Category == "" || utf8.RuneCountInString(project.Category) > 60 {
		return fmt.Errorf("project category is required and must be 60 characters or fewer")
	}
	if project.DeploymentStatus != "deployed" && project.DeploymentStatus != "not_deployed" {
		return fmt.Errorf("deployment status must be deployed or not_deployed")
	}
	if len(project.Technologies) > 20 {
		return fmt.Errorf("a project can list at most 20 technologies")
	}
	for _, technology := range project.Technologies {
		if strings.TrimSpace(technology) == "" || utf8.RuneCountInString(technology) > 40 {
			return fmt.Errorf("technology tags must be 1-40 characters")
		}
	}
	if !validOptionalHTTPSURL(project.LiveDemoURL) || !validOptionalHTTPSURL(project.GitHubURL) {
		return fmt.Errorf("project URLs must be valid HTTPS URLs")
	}
	return nil
}

func validOptionalHTTPSURL(value string) bool {
	if value == "" {
		return true
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == ""
}
