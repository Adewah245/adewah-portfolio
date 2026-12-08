package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"adewah-portfolio/backend/model"
)

type fakeStore struct {
	pingErr error
	saveErr error
	saved   []model.ContactMessage
}

func (store *fakeStore) PingContext(context.Context) error {
	return store.pingErr
}

func (store *fakeStore) SaveContact(_ context.Context, message model.ContactMessage) error {
	store.saved = append(store.saved, message)
	return store.saveErr
}

func (store *fakeStore) ListProjects(context.Context) ([]model.Project, error) {
	return model.Projects(), nil
}

func (store *fakeStore) GetProject(_ context.Context, id string) (model.Project, error) {
	for _, project := range model.Projects() {
		if project.ID == id {
			return project, nil
		}
	}
	return model.Project{}, model.ErrNotFound
}

func (*fakeStore) CreateProject(context.Context, model.Project) error        { return nil }
func (*fakeStore) UpdateProject(context.Context, model.Project) error        { return nil }
func (*fakeStore) SetDeploymentStatus(context.Context, string, string) error { return nil }
func (*fakeStore) SetTrackingEnabled(context.Context, string, bool) error    { return nil }

func testAPI(store Store) *API {
	return New(store, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestListProjectsReturnsVerifiedData(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	recorder := httptest.NewRecorder()
	testAPI(&fakeStore{}).ListProjects(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var projects []model.Project
	if err := json.NewDecoder(recorder.Body).Decode(&projects); err != nil {
		t.Fatalf("decode project response: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("got %d projects, want 2", len(projects))
	}

	if projects[0].ID != "my-padi" || projects[0].DeploymentStatus != "deployed" || projects[0].GitHubURL != "" || projects[0].LiveDemoURL != "" {
		t.Errorf("My PADI includes unverified fields or incorrect status: %+v", projects[0])
	}
	if projects[1].ID != "agrilinks" || projects[1].DeploymentStatus != "not_deployed" || projects[1].LiveDemoURL != "" {
		t.Errorf("Agrilinks includes an unverified demo or incorrect status: %+v", projects[1])
	}
}

func TestGetProject(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{name: "known project", path: "/api/projects/agrilinks", wantStatus: http.StatusOK},
		{name: "unknown project", path: "/api/projects/missing", wantStatus: http.StatusNotFound},
		{name: "nested path", path: "/api/projects/agrilinks/extra", wantStatus: http.StatusNotFound},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			recorder := httptest.NewRecorder()
			testAPI(&fakeStore{}).GetProject(recorder, request)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, test.wantStatus)
			}
		})
	}
}

func TestCreateContact(t *testing.T) {
	store := &fakeStore{}
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/contact",
		strings.NewReader(`{"name":"  Ada Lovelace ","email":"ada@example.com","message":"  Hello there.  "}`),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	testAPI(store).CreateContact(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}
	if len(store.saved) != 1 {
		t.Fatalf("saved %d messages, want 1", len(store.saved))
	}
	if store.saved[0] != (model.ContactMessage{Name: "Ada Lovelace", Email: "ada@example.com", Message: "Hello there."}) {
		t.Errorf("stored message = %+v, want trimmed values", store.saved[0])
	}
}

func TestCreateContactRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
	}{
		{name: "unsupported content type", contentType: "text/plain", body: "hello", wantStatus: http.StatusUnsupportedMediaType},
		{name: "malformed JSON", contentType: "application/json", body: "{", wantStatus: http.StatusBadRequest},
		{name: "invalid email", contentType: "application/json", body: `{"name":"Ada","email":"not-an-email","message":"Hello"}`, wantStatus: http.StatusUnprocessableEntity},
		{name: "unknown field", contentType: "application/json", body: `{"name":"Ada","email":"ada@example.com","message":"Hello","role":"admin"}`, wantStatus: http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &fakeStore{}
			request := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			recorder := httptest.NewRecorder()

			testAPI(store).CreateContact(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if len(store.saved) != 0 {
				t.Fatalf("saved invalid message: %+v", store.saved)
			}
			assertJSONError(t, recorder)
		})
	}
}

func TestCreateContactSizeLimitAndDatabaseAvailability(t *testing.T) {
	store := &fakeStore{}
	largeBody := `{"name":"Ada","email":"ada@example.com","message":"` + strings.Repeat("x", maxContactBodyBytes) + `"}`
	request := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(largeBody))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	testAPI(store).CreateContact(recorder, request)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized request status = %d, want %d", recorder.Code, http.StatusRequestEntityTooLarge)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/contact", bytes.NewBufferString(`{}`))
	request.Header.Set("Content-Type", "application/json")
	recorder = httptest.NewRecorder()
	testAPI(nil).CreateContact(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("no-database status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
}

func TestCreateContactDoesNotExposeStorageErrors(t *testing.T) {
	store := &fakeStore{saveErr: errors.New("private database detail")}
	request := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(`{"name":"Ada","email":"ada@example.com","message":"Hello"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	testAPI(store).CreateContact(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if strings.Contains(recorder.Body.String(), "private database detail") {
		t.Fatal("response exposed an internal database error")
	}
}

func assertJSONError(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want JSON", got)
	}
	var response errorResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if response.Error.Code == "" || response.Error.Message == "" {
		t.Fatalf("incomplete error response: %+v", response)
	}
}
