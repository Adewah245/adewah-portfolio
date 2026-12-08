package database

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"adewah-portfolio/backend/handlers"
	"adewah-portfolio/backend/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func TestContactPersistsInPostgreSQL(t *testing.T) {
	client := openIsolatedTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var migrationCount int
	if err := client.db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&migrationCount); err != nil {
		t.Fatalf("read applied migrations: %v", err)
	}
	if migrationCount != 1 {
		t.Fatalf("applied migration count = %d, want 1", migrationCount)
	}
	projects, err := client.ListProjects(ctx)
	if err != nil {
		t.Fatalf("read seeded projects: %v", err)
	}
	var agrilinksFound bool
	for _, seededProject := range projects {
		if seededProject.ID == "agrilinks" && seededProject.DeploymentStatus == "not_deployed" {
			agrilinksFound = true
		}
	}
	if len(projects) != 2 || !agrilinksFound {
		t.Fatalf("seeded project data is incomplete or inaccurate: %+v", projects)
	}

	randomID := integrationID(t)
	message := model.ContactMessage{
		Name:    "Temporary API integration test",
		Email:   "portfolio-test@invalid.example",
		Message: "temporary-" + randomID,
	}
	requestBody, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("encode test contact: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/contact", bytes.NewReader(requestBody))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handlers.New(client, slog.New(slog.NewTextHandler(io.Discard, nil))).CreateContact(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("POST /api/contact status = %d, want %d", recorder.Code, http.StatusCreated)
	}
	var storedMessage string
	if err := client.db.QueryRowContext(ctx, `
		SELECT message FROM portfolio_contact_messages WHERE name = $1 AND email = $2 AND message = $3
	`, message.Name, message.Email, message.Message).Scan(&storedMessage); err != nil {
		t.Fatalf("read stored contact: %v", err)
	}
	if storedMessage != message.Message {
		t.Fatalf("stored message = %q, want the generated temporary record", storedMessage)
	}

	projectID := "test-" + randomID
	project := model.Project{
		ID: projectID, Title: "Temporary Integration Project", Description: "Disposable project fixture.",
		Category: "Backend", Technologies: []string{"Go"}, DeploymentStatus: "not_deployed",
	}
	if err := client.CreateProject(ctx, project); err != nil {
		t.Fatalf("create project: %v", err)
	}
	project.Description = "Updated disposable project fixture."
	if err := client.UpdateProject(ctx, project); err != nil {
		t.Fatalf("update project: %v", err)
	}
	if err := client.SetDeploymentStatus(ctx, projectID, "deployed"); err != nil {
		t.Fatalf("update deployment status: %v", err)
	}
	if err := client.SetTrackingEnabled(ctx, projectID, true); err != nil {
		t.Fatalf("enable project tracking: %v", err)
	}
	storedProject, err := client.GetProject(ctx, projectID)
	if err != nil || storedProject.Description != project.Description ||
		storedProject.DeploymentStatus != "deployed" || !storedProject.TrackingEnabled {
		t.Fatalf("project CRUD result = %+v, error = %v", storedProject, err)
	}

	keyID := "key-" + randomID[:20]
	projectSecret := "secret-" + randomID
	secretHash := sha256.Sum256([]byte(projectSecret))
	if err := client.RotateProjectCredential(ctx, projectID, keyID, secretHash[:]); err != nil {
		t.Fatalf("create project credential: %v", err)
	}
	authenticatedProject, err := client.AuthenticateProjectCredential(ctx, keyID, secretHash[:])
	if err != nil || authenticatedProject != projectID {
		t.Fatalf("authenticate project credential = %q, error = %v", authenticatedProject, err)
	}
	wrongHash := sha256.Sum256([]byte("wrong secret"))
	if _, err := client.AuthenticateProjectCredential(ctx, keyID, wrongHash[:]); !errors.Is(err, model.ErrInvalidProjectCredential) {
		t.Fatalf("invalid project credential error = %v", err)
	}

	userRef := hashFixture("registered-user:" + randomID)
	identityRef := hashFixture("shared-person:" + randomID)
	registration := model.ProjectRegistration{
		ProjectID: projectID, UserRefHash: userRef, IdentityRefHash: identityRef,
		IdempotencyKey: "registration-" + randomID, IdentityConsented: true,
	}
	if inserted, err := client.RecordRegistration(ctx, registration); err != nil || !inserted {
		t.Fatalf("record registration: inserted=%t error=%v", inserted, err)
	}
	registration.IdempotencyKey = "duplicate-registration-" + randomID
	if inserted, err := client.RecordRegistration(ctx, registration); err != nil || inserted {
		t.Fatalf("deduplicate registration: inserted=%t error=%v", inserted, err)
	}

	visitorHash := hashFixture("visitor:" + randomID)
	sessionHash := hashFixture("session:" + randomID)
	pageEvent := model.VisitorEvent{
		IdempotencyKey: "page-" + randomID, EventType: "portfolio_page_view",
		VisitorHash: visitorHash, SessionHash: sessionHash, Path: "/",
		DeviceCategory: "desktop", BrowserCategory: "other",
	}
	if inserted, err := client.RecordVisitorEvent(ctx, pageEvent); err != nil || !inserted {
		t.Fatalf("record first portfolio view: inserted=%t error=%v", inserted, err)
	}
	if inserted, err := client.RecordVisitorEvent(ctx, pageEvent); err != nil || inserted {
		t.Fatalf("idempotent page view: inserted=%t error=%v", inserted, err)
	}
	pageEvent.IdempotencyKey = "page-again-" + randomID
	if inserted, err := client.RecordVisitorEvent(ctx, pageEvent); err != nil || !inserted {
		t.Fatalf("record same-session portfolio view: inserted=%t error=%v", inserted, err)
	}
	pageEvent.IdempotencyKey = "page-return-" + randomID
	pageEvent.SessionHash = hashFixture("return-session:" + randomID)
	if inserted, err := client.RecordVisitorEvent(ctx, pageEvent); err != nil || !inserted {
		t.Fatalf("record returning portfolio view: inserted=%t error=%v", inserted, err)
	}

	for _, eventType := range []string{"project_card_view", "project_outbound_click", "application_visit"} {
		event := model.VisitorEvent{
			IdempotencyKey: eventType + "-" + randomID,
			EventType:      eventType,
			ProjectID:      projectID,
		}
		if eventType == "application_visit" {
			event.ProjectUserHash = hashFixture("app-visitor:" + randomID)
		} else {
			event.VisitorHash = visitorHash
		}
		if inserted, err := client.RecordVisitorEvent(ctx, event); err != nil || !inserted {
			t.Fatalf("record %s: inserted=%t error=%v", eventType, inserted, err)
		}
	}
	unregisteredVisit := model.VisitorEvent{
		IdempotencyKey:  "unregistered-visit-" + randomID,
		EventType:       "application_visit",
		ProjectID:       projectID,
		ProjectUserHash: hashFixture("not-registered:" + randomID),
	}
	if _, err := client.RecordVisitorEvent(ctx, unregisteredVisit); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("unregistered application visit error = %v, want ErrNotFound", err)
	}

	activity := model.ProjectActivity{
		ProjectID: projectID, UserRefHash: userRef, EventType: "task_completed",
		IdempotencyKey: "activity-" + randomID,
	}
	if inserted, err := client.RecordActivity(ctx, activity); err != nil || !inserted {
		t.Fatalf("record qualifying activity: inserted=%t error=%v", inserted, err)
	}
	activity.IdempotencyKey = "activity-retry-" + randomID
	if inserted, err := client.RecordActivity(ctx, activity); err != nil || !inserted {
		t.Fatalf("record another qualifying activity: inserted=%t error=%v", inserted, err)
	}
	unregisteredActivity := model.ProjectActivity{
		ProjectID: projectID, UserRefHash: hashFixture("not-registered:" + randomID),
		EventType: "meaningful_action", IdempotencyKey: "unregistered-activity-" + randomID,
	}
	if _, err := client.RecordActivity(ctx, unregisteredActivity); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("unregistered activity error = %v, want ErrNotFound", err)
	}
	if err := client.SetIdentityLink(ctx, projectID, userRef, identityRef, true); err != nil {
		t.Fatalf("set consented identity link: %v", err)
	}

	visitors, err := client.VisitorAnalytics(ctx, 7)
	if err != nil {
		t.Fatalf("read visitor analytics: %v", err)
	}
	today := time.Now().UTC().Format("2006-01-02")
	var todayVisitors model.DailyVisitorMetric
	for _, entry := range visitors.Daily {
		if entry.Day == today {
			todayVisitors = entry
		}
	}
	if todayVisitors.PortfolioPageViews != 3 || todayVisitors.PortfolioUniqueVisitors != 1 ||
		todayVisitors.NewVisitors != 1 || todayVisitors.ReturningVisitors != 1 {
		t.Fatalf("daily visitor metrics = %+v", todayVisitors)
	}
	projectReport, err := client.ProjectAnalytics(ctx, projectID)
	if err != nil {
		t.Fatalf("read project analytics: %v", err)
	}
	if projectReport.ApplicationVisits == nil || *projectReport.ApplicationVisits != 1 ||
		projectReport.RegisteredAccounts == nil || *projectReport.RegisteredAccounts != 1 ||
		projectReport.DAU == nil || *projectReport.DAU != 1 {
		t.Fatalf("project analytics = %+v", projectReport)
	}
	users, err := client.UserAnalytics(ctx, 7)
	if err != nil {
		t.Fatalf("read user analytics: %v", err)
	}
	if users.ProjectAccounts != 1 || users.UniquePeople == nil || *users.UniquePeople != 1 || users.IdentityMatchingCoverage != 1 {
		t.Fatalf("user analytics = %+v", users)
	}
	if err := client.SetIdentityLink(ctx, projectID, userRef, "", false); err != nil {
		t.Fatalf("revoke consented identity link: %v", err)
	}
	if err := client.RevokeVisitorConsent(ctx, visitorHash); err != nil {
		t.Fatalf("revoke visitor consent: %v", err)
	}
	var visitorRows int
	if err := client.db.QueryRowContext(ctx, `SELECT count(*) FROM anonymous_visitors WHERE visitor_hash = $1`, visitorHash).Scan(&visitorRows); err != nil {
		t.Fatalf("check visitor deletion: %v", err)
	}
	if visitorRows != 0 {
		t.Fatalf("visitor identifier remains after consent revocation: %d rows", visitorRows)
	}

	adminHash := []byte("test-bcrypt-hash")
	if err := client.CreateFirstAdmin(ctx, "admin-"+randomID, "admin@example.invalid", adminHash); err != nil {
		t.Fatalf("create initial admin record: %v", err)
	}
	if err := client.CreateFirstAdmin(ctx, "admin-duplicate-"+randomID, "second@example.invalid", adminHash); !errors.Is(err, model.ErrAdminAlreadyInitialized) {
		t.Fatalf("second initial admin error = %v", err)
	}
	admin, err := client.AdminByEmail(ctx, "admin@example.invalid")
	if err != nil || admin.Email != "admin@example.invalid" {
		t.Fatalf("read admin record = %+v, error = %v", admin, err)
	}
	tokenHash := sha256.Sum256([]byte("admin-session:" + randomID))
	csrfHash := sha256.Sum256([]byte("csrf:" + randomID))
	if err := client.CreateAdminSession(ctx, tokenHash[:], csrfHash[:], admin.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create admin session: %v", err)
	}
	session, err := client.FindAdminSession(ctx, tokenHash[:])
	if err != nil || session.ID != admin.ID {
		t.Fatalf("read admin session = %+v, error = %v", session, err)
	}
	if err := client.WriteAuditLog(ctx, admin.ID, "test.action", "test", projectID, map[string]string{"fixture": "true"}); err != nil {
		t.Fatalf("write audit log: %v", err)
	}
	if err := client.DeleteAdminSession(ctx, tokenHash[:]); err != nil {
		t.Fatalf("delete admin session: %v", err)
	}
}

func openIsolatedTestStore(t *testing.T) *Client {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	adminDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatalf("open PostgreSQL test connection: %v", err)
	}
	if err := adminDB.PingContext(ctx); err != nil {
		adminDB.Close()
		t.Fatalf("ping PostgreSQL test connection: %v", err)
	}
	schema := "portfolio_test_" + integrationID(t)
	if _, err := adminDB.ExecContext(ctx, `CREATE SCHEMA `+schema); err != nil {
		adminDB.Close()
		t.Fatalf("create isolated integration schema: %v", err)
	}
	t.Cleanup(func() {
		if err := adminDB.Close(); err != nil {
			t.Errorf("close PostgreSQL setup connection: %v", err)
		}
	})
	t.Cleanup(func() {
		if _, err := adminDB.ExecContext(context.Background(), `DROP SCHEMA `+schema+` CASCADE`); err != nil {
			t.Errorf("drop isolated integration schema: %v", err)
		}
	})

	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse PostgreSQL test connection: %v", err)
	}
	db := stdlib.OpenDB(*config, stdlib.OptionAfterConnect(func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET search_path TO `+schema)
		return err
	}))
	db.SetMaxOpenConns(1)
	var client *Client
	t.Cleanup(func() {
		if client != nil {
			resetCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if _, err := db.ExecContext(resetCtx, `RESET search_path`); err != nil {
				t.Errorf("reset PostgreSQL test connection search path: %v", err)
			}
			cancel()
			if err := client.Close(); err != nil {
				t.Errorf("close isolated PostgreSQL test store: %v", err)
			}
			return
		}
		if err := db.Close(); err != nil {
			t.Errorf("close isolated PostgreSQL database handle: %v", err)
		}
	})
	var currentSchema string
	if err := db.QueryRowContext(ctx, `SELECT current_schema()`).Scan(&currentSchema); err != nil {
		t.Fatalf("read isolated PostgreSQL schema: %v", err)
	}
	if currentSchema != schema {
		t.Fatalf("PostgreSQL connection uses schema %q, want isolated schema %q", currentSchema, schema)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	client, err = openDB(ctx, db, logger)
	if err != nil {
		client = nil
		t.Fatalf("migrate isolated PostgreSQL schema: %v", err)
	}
	return client
}

func integrationID(t *testing.T) string {
	t.Helper()
	value := make([]byte, 12)
	if _, err := rand.Read(value); err != nil {
		t.Fatalf("generate integration identifier: %v", err)
	}
	return hex.EncodeToString(value)
}

func hashFixture(value string) string {
	hash := sha256.Sum256([]byte(value))
	return fmt.Sprintf("%x", hash[:])
}
