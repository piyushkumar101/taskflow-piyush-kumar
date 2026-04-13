package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/piyus/taskflow-piyus/backend/internal/auth"
	"github.com/piyus/taskflow-piyus/backend/internal/database"
	"github.com/piyus/taskflow-piyus/backend/internal/httpapi"
	"github.com/piyus/taskflow-piyus/backend/internal/httpapi/handlers"
	"github.com/piyus/taskflow-piyus/backend/internal/repository"
	"github.com/piyus/taskflow-piyus/backend/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	seedProjectID      = "33333333-3333-3333-3333-333333333333"
	seedAssigneeTaskID = "55555555-5555-5555-5555-555555555555"
)

type integrationEnv struct {
	containerID string
	embeddedDB  *embeddedpostgres.EmbeddedPostgres
	databaseURL string
	server      *httptest.Server
	db          *pgxpool.Pool
	reset       func(context.Context) error
}

var testEnv *integrationEnv
var setupErr error

func TestMain(m *testing.M) {
	ctx := context.Background()
	testEnv, setupErr = newIntegrationEnv(ctx)

	code := m.Run()

	if testEnv != nil && testEnv.server != nil {
		testEnv.server.Close()
	}
	if testEnv != nil && testEnv.db != nil {
		testEnv.db.Close()
	}
	if testEnv != nil && testEnv.containerID != "" {
		stopContainer(ctx, testEnv.containerID)
	}
	if testEnv != nil && testEnv.embeddedDB != nil {
		_ = testEnv.embeddedDB.Stop()
	}

	os.Exit(code)
}

func newIntegrationEnv(ctx context.Context) (*integrationEnv, error) {
	if err := dockerAvailable(); err == nil {
		env, dockerErr := newDockerIntegrationEnv(ctx)
		if dockerErr == nil {
			return env, nil
		}
	}

	return newEmbeddedIntegrationEnv(ctx)
}

func newDockerIntegrationEnv(ctx context.Context) (*integrationEnv, error) {
	containerID, databaseURL, err := startPostgres(ctx)
	if err != nil {
		return nil, err
	}

	env, err := newHTTPIntegrationEnv(ctx, databaseURL)
	if err != nil {
		stopContainer(ctx, containerID)
		return nil, err
	}

	env.containerID = containerID
	return env, nil
}

func newEmbeddedIntegrationEnv(ctx context.Context) (*integrationEnv, error) {
	postgres := embeddedpostgres.NewDatabase(
		embeddedpostgres.DefaultConfig().
			Version(embeddedpostgres.V16).
			Port(55432).
			Database("taskflow_test").
			Username("postgres").
			Password("postgres"),
	)

	if err := postgres.Start(); err != nil {
		return nil, fmt.Errorf("start embedded postgres: %w", err)
	}

	databaseURL := "postgres://postgres:postgres@localhost:55432/taskflow_test?sslmode=disable"
	env, err := newHTTPIntegrationEnv(ctx, databaseURL)
	if err != nil {
		_ = postgres.Stop()
		return nil, err
	}

	env.embeddedDB = postgres
	return env, nil
}

func newHTTPIntegrationEnv(ctx context.Context, databaseURL string) (*integrationEnv, error) {
	db, err := waitForDatabase(ctx, databaseURL)
	if err != nil {
		return nil, err
	}

	if err := database.RunMigrations(databaseURL); err != nil {
		return nil, err
	}

	if err := database.RunSeed(ctx, db); err != nil {
		return nil, err
	}

	jwtManager := auth.NewJWTManager("integration-secret", "taskflow-test", 24*time.Hour)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	userRepo := repository.NewUserRepository(db)
	projectRepo := repository.NewProjectRepository(db)
	taskRepo := repository.NewTaskRepository(db)

	authService := service.NewAuthService(userRepo, jwtManager)
	projectService := service.NewProjectService(projectRepo, taskRepo)
	taskService := service.NewTaskService(projectRepo, taskRepo, userRepo)

	router := httpapi.NewRouter(httpapi.Dependencies{
		Logger:         logger,
		JWTManager:     jwtManager,
		AuthHandler:    handlers.NewAuthHandler(authService),
		ProjectHandler: handlers.NewProjectHandler(projectService, taskService),
		TaskHandler:    handlers.NewTaskHandler(taskService),
	})

	server := httptest.NewServer(router)

	return &integrationEnv{
		databaseURL: databaseURL,
		server:      server,
		db:          db,
		reset: func(ctx context.Context) error {
			if _, err := db.Exec(ctx, `TRUNCATE TABLE tasks, projects, users CASCADE`); err != nil {
				return err
			}
			return database.RunSeed(ctx, db)
		},
	}, nil
}

func dockerAvailable() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	command := exec.CommandContext(ctx, "docker", "info", "--format", "{{.ServerVersion}}")
	output, err := command.CombinedOutput()
	if err == nil {
		return nil
	}

	if ctx.Err() != nil {
		return fmt.Errorf("docker daemon check timed out")
	}

	return fmt.Errorf("docker daemon unavailable: %s", strings.TrimSpace(string(output)))
}

func startPostgres(ctx context.Context) (string, string, error) {
	runCommand := exec.CommandContext(ctx, "docker", "run", "-d", "--rm",
		"-e", "POSTGRES_DB=taskflow_test",
		"-e", "POSTGRES_USER=postgres",
		"-e", "POSTGRES_PASSWORD=postgres",
		"-P",
		"postgres:16-alpine",
	)
	output, err := runCommand.CombinedOutput()
	if err != nil {
		return "", "", fmt.Errorf("docker run postgres: %w (%s)", err, strings.TrimSpace(string(output)))
	}

	containerID := strings.TrimSpace(string(output))
	port, err := dockerPort(ctx, containerID)
	if err != nil {
		stopContainer(ctx, containerID)
		return "", "", err
	}

	databaseURL := fmt.Sprintf("postgres://postgres:postgres@localhost:%s/taskflow_test?sslmode=disable", port)
	return containerID, databaseURL, nil
}

func waitForDatabase(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	var lastErr error

	for attempt := 1; attempt <= 30; attempt++ {
		db, err := database.Connect(ctx, databaseURL, 5)
		if err == nil {
			return db, nil
		}

		lastErr = err
		time.Sleep(2 * time.Second)
	}

	return nil, lastErr
}

func dockerPort(ctx context.Context, containerID string) (string, error) {
	for attempt := 1; attempt <= 15; attempt++ {
		portCommand := exec.CommandContext(ctx, "docker", "port", containerID, "5432/tcp")
		output, err := portCommand.CombinedOutput()
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(output)), "\n")
			if len(lines) > 0 {
				parts := strings.Split(lines[0], ":")
				if len(parts) > 1 {
					return strings.TrimSpace(parts[len(parts)-1]), nil
				}
			}
		}
		time.Sleep(1 * time.Second)
	}

	return "", fmt.Errorf("could not resolve docker port for container %s", containerID)
}

func stopContainer(ctx context.Context, containerID string) {
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", containerID).Run()
}

func TestAuthRegisterLoginFlow(t *testing.T) {
	requireIntegration(t)
	resetEnv(t)

	status, body := requestJSON(t, http.MethodPost, "/auth/register", "", map[string]any{
		"name":     "New User",
		"email":    "new.user@example.com",
		"password": "password123",
	})
	assertStatus(t, status, http.StatusCreated, body)

	registerResponse := decodeMap(t, body)
	token, ok := registerResponse["token"].(string)
	if !ok || token == "" {
		t.Fatalf("expected token in register response, got %s", body)
	}

	status, body = requestJSON(t, http.MethodGet, "/projects", token, nil)
	assertStatus(t, status, http.StatusOK, body)

	status, body = requestJSON(t, http.MethodPost, "/auth/login", "", map[string]any{
		"email":    "new.user@example.com",
		"password": "password123",
	})
	assertStatus(t, status, http.StatusOK, body)
}

func TestUnauthorizedRequestsNeedToken(t *testing.T) {
	requireIntegration(t)
	resetEnv(t)

	status, body := requestJSON(t, http.MethodGet, "/projects", "", nil)
	assertStatus(t, status, http.StatusUnauthorized, body)
}

func TestProjectTaskAndStatsFlow(t *testing.T) {
	requireIntegration(t)
	resetEnv(t)

	token := login(t, "test@example.com", "password123")

	status, body := requestJSON(t, http.MethodGet, "/projects", token, nil)
	assertStatus(t, status, http.StatusOK, body)

	projectList := decodeMap(t, body)
	projects := projectList["projects"].([]any)
	if len(projects) != 1 {
		t.Fatalf("expected 1 project, got %d", len(projects))
	}

	status, body = requestJSON(t, http.MethodGet, "/projects/"+seedProjectID+"/tasks?status=in_progress", token, nil)
	assertStatus(t, status, http.StatusOK, body)

	taskList := decodeMap(t, body)
	tasks := taskList["tasks"].([]any)
	if len(tasks) != 1 {
		t.Fatalf("expected 1 in-progress task, got %d", len(tasks))
	}

	status, body = requestJSON(t, http.MethodPost, "/projects/"+seedProjectID+"/tasks", token, map[string]any{
		"title":       "Ship reviewer-ready stats endpoint",
		"description": "Created during integration tests",
		"priority":    "high",
		"assignee_id": "22222222-2222-2222-2222-222222222222",
		"due_date":    "2026-04-20",
	})
	assertStatus(t, status, http.StatusCreated, body)

	status, body = requestJSON(t, http.MethodGet, "/projects/"+seedProjectID+"/stats", token, nil)
	assertStatus(t, status, http.StatusOK, body)

	stats := decodeMap(t, body)
	byStatus := stats["by_status"].(map[string]any)
	if int(byStatus["todo"].(float64)) != 2 {
		t.Fatalf("expected todo count to be 2, got %v", byStatus["todo"])
	}
}

func TestAssigneeCanOnlyChangeStatus(t *testing.T) {
	requireIntegration(t)
	resetEnv(t)

	token := login(t, "alex@example.com", "password123")

	status, body := requestJSON(t, http.MethodGet, "/projects", token, nil)
	assertStatus(t, status, http.StatusOK, body)

	status, body = requestJSON(t, http.MethodPatch, "/tasks/"+seedAssigneeTaskID, token, map[string]any{
		"status": "done",
	})
	assertStatus(t, status, http.StatusOK, body)

	updatedTask := decodeMap(t, body)
	if updatedTask["status"] != "done" {
		t.Fatalf("expected task status to change to done, got %v", updatedTask["status"])
	}

	status, body = requestJSON(t, http.MethodPatch, "/tasks/"+seedAssigneeTaskID, token, map[string]any{
		"title": "Should be rejected",
	})
	assertStatus(t, status, http.StatusForbidden, body)

	status, body = requestJSON(t, http.MethodDelete, "/tasks/"+seedAssigneeTaskID, token, nil)
	assertStatus(t, status, http.StatusForbidden, body)
}

func resetEnv(t *testing.T) {
	t.Helper()
	if err := testEnv.reset(context.Background()); err != nil {
		t.Fatalf("reset database: %v", err)
	}
}

func requireIntegration(t *testing.T) {
	t.Helper()
	if setupErr != nil {
		t.Skipf("integration environment unavailable: %v", setupErr)
	}
}

func login(t *testing.T, email, password string) string {
	t.Helper()

	status, body := requestJSON(t, http.MethodPost, "/auth/login", "", map[string]any{
		"email":    email,
		"password": password,
	})
	assertStatus(t, status, http.StatusOK, body)

	response := decodeMap(t, body)
	token, ok := response["token"].(string)
	if !ok || token == "" {
		t.Fatalf("expected token in login response, got %s", body)
	}

	return token
}

func requestJSON(t *testing.T, method, path, token string, payload any) (int, []byte) {
	t.Helper()

	var bodyReader io.Reader
	if payload != nil {
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		bodyReader = bytes.NewReader(body)
	}

	request, err := http.NewRequest(method, testEnv.server.URL+path, bodyReader)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}

	return response.StatusCode, body
}

func decodeMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode json body: %v (%s)", err, string(body))
	}
	return payload
}

func assertStatus(t *testing.T, actual, expected int, body []byte) {
	t.Helper()
	if actual != expected {
		t.Fatalf("expected status %d, got %d: %s", expected, actual, string(body))
	}
}
