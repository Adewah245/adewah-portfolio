package router

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"adewah-portfolio/backend/config"
	"adewah-portfolio/backend/handlers"
)

func TestStaticRouterServesOnlyPublicFrontendFiles(t *testing.T) {
	frontendDir := t.TempDir()
	for name, content := range map[string]string{
		"index.html": "<h1>Portfolio</h1>",
		"styles.css": "body {}",
		"script.js":  "const ready = true;",
		".env":       "DATABASE_URL=private",
	} {
		if err := os.WriteFile(filepath.Join(frontendDir, name), []byte(content), 0600); err != nil {
			t.Fatalf("write fixture %s: %v", name, err)
		}
	}

	api := handlers.New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler := New(config.Config{FrontendDir: frontendDir}, api)

	for _, path := range []string{"/", "/styles.css", "/script.js"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", path, recorder.Code, http.StatusOK)
		}
	}

	request := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMovedPermanently || recorder.Header().Get("Location") != "./" {
		t.Fatalf("GET /index.html status/location = %d/%q, want redirect to ./", recorder.Code, recorder.Header().Get("Location"))
	}

	request = httptest.NewRequest(http.MethodGet, "/.env", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("GET /.env status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
	if got := recorder.Body.String(); got == "DATABASE_URL=private" {
		t.Fatal("static router exposed an environment file")
	}
}

func TestUnknownAPIRouteReturnsJSON(t *testing.T) {
	api := handlers.New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler := New(config.Config{FrontendDir: t.TempDir()}, api)
	request := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want JSON", got)
	}
}
