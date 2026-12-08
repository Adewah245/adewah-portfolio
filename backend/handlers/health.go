package handlers

import (
	"context"
	"net/http"
)

type healthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

func (api *API) Health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET for this endpoint.")
		return
	}

	response := healthResponse{Status: "ok", Database: "not_configured"}
	if api.store != nil {
		ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
		defer cancel()

		if err := api.store.PingContext(ctx); err != nil {
			api.logger.Error("database health check failed", "error", err)
			response.Status = "unavailable"
			response.Database = "unavailable"
			writeJSON(w, api.logger, http.StatusServiceUnavailable, response)
			return
		}
		response.Database = "connected"
	}

	writeJSON(w, api.logger, http.StatusOK, response)
}
