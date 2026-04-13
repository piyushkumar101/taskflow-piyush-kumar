package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/piyus/taskflow-piyus/backend/internal/domain"
	httpmiddleware "github.com/piyus/taskflow-piyus/backend/internal/httpapi/middleware"
	"github.com/piyus/taskflow-piyus/backend/internal/httpapi/response"
	"github.com/piyus/taskflow-piyus/backend/internal/validation"

	"github.com/google/uuid"
)

func decodeJSON(r *http.Request, destination any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("body must contain a single JSON object")
	}
	return nil
}

func handleError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}

	var validationErr *validation.Error
	switch {
	case errors.As(err, &validationErr):
		response.Validation(w, validationErr.Fields)
	case errors.Is(err, domain.ErrUnauthorized):
		response.Error(w, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, domain.ErrForbidden):
		response.Error(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, domain.ErrNotFound):
		response.Error(w, http.StatusNotFound, "not found")
	default:
		response.Error(w, http.StatusInternalServerError, "internal server error")
	}
}

func currentUser(r *http.Request) httpmiddleware.CurrentUser {
	user, _ := httpmiddleware.GetCurrentUser(r)
	return user
}

func parsePaginationParams(r *http.Request) (int, int, validation.Errors) {
	fields := validation.Errors{}

	page := 1
	if rawPage := strings.TrimSpace(r.URL.Query().Get("page")); rawPage != "" {
		value, err := strconv.Atoi(rawPage)
		if err != nil || value < 1 {
			fields.Add("page", "must be a positive integer")
		} else {
			page = value
		}
	}

	limit := 10
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		value, err := strconv.Atoi(rawLimit)
		if err != nil || value < 1 {
			fields.Add("limit", "must be a positive integer")
		} else {
			limit = value
		}
	}

	return page, limit, fields
}

func formatDate(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.Format("2006-01-02")
	return &formatted
}

func toProjectResponse(project domain.Project) map[string]any {
	return map[string]any{
		"id":          project.ID,
		"name":        project.Name,
		"description": project.Description,
		"owner_id":    project.OwnerID,
		"created_at":  project.CreatedAt,
	}
}

func toTaskResponse(task domain.Task) map[string]any {
	return map[string]any{
		"id":          task.ID,
		"title":       task.Title,
		"description": task.Description,
		"status":      task.Status,
		"priority":    task.Priority,
		"project_id":  task.ProjectID,
		"creator_id":  task.CreatorID,
		"assignee_id": task.AssigneeID,
		"due_date":    formatDate(task.DueDate),
		"created_at":  task.CreatedAt,
		"updated_at":  task.UpdatedAt,
	}
}

func parseUUID(value string) (uuid.UUID, error) {
	return uuid.Parse(strings.TrimSpace(value))
}
