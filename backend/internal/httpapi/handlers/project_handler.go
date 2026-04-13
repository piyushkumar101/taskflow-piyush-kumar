package handlers

import (
	"net/http"

	"github.com/piyus/taskflow-piyus/backend/internal/domain"
	"github.com/piyus/taskflow-piyus/backend/internal/httpapi/response"
	"github.com/piyus/taskflow-piyus/backend/internal/service"
	"github.com/piyus/taskflow-piyus/backend/internal/validation"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type ProjectHandler struct {
	projects *service.ProjectService
	tasks    *service.TaskService
}

type createProjectRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type updateProjectRequest struct {
	Name        validation.OptionalString `json:"name"`
	Description validation.OptionalString `json:"description"`
}

type createTaskRequest struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Priority    string  `json:"priority"`
	AssigneeID  *string `json:"assignee_id"`
	DueDate     *string `json:"due_date"`
}

func NewProjectHandler(projectService *service.ProjectService, taskService *service.TaskService) *ProjectHandler {
	return &ProjectHandler{
		projects: projectService,
		tasks:    taskService,
	}
}

func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	page, limit, fields := parsePaginationParams(r)
	if fields.HasAny() {
		response.Validation(w, fields)
		return
	}

	projects, pagination, err := h.projects.List(r.Context(), currentUser(r).ID, page, limit)
	if err != nil {
		handleError(w, err)
		return
	}

	projectResponses := make([]map[string]any, 0, len(projects))
	for _, project := range projects {
		projectResponses = append(projectResponses, toProjectResponse(project))
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"projects":   projectResponses,
		"pagination": pagination,
	})
}

func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	var request createProjectRequest
	if err := decodeJSON(r, &request); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	project, err := h.projects.Create(r.Context(), currentUser(r).ID, service.CreateProjectInput{
		Name:        request.Name,
		Description: request.Description,
	})
	if err != nil {
		handleError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, toProjectResponse(project))
}

func (h *ProjectHandler) Get(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	project, tasks, err := h.projects.Get(r.Context(), currentUser(r).ID, projectID)
	if err != nil {
		handleError(w, err)
		return
	}

	taskResponses := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		taskResponses = append(taskResponses, toTaskResponse(task))
	}

	payload := toProjectResponse(project)
	payload["tasks"] = taskResponses
	response.JSON(w, http.StatusOK, payload)
}

func (h *ProjectHandler) Update(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	var request updateProjectRequest
	if err := decodeJSON(r, &request); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	project, err := h.projects.Update(r.Context(), currentUser(r).ID, projectID, service.UpdateProjectInput{
		Name:        request.Name,
		Description: request.Description,
	})
	if err != nil {
		handleError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, toProjectResponse(project))
}

func (h *ProjectHandler) Delete(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	if err := h.projects.Delete(r.Context(), currentUser(r).ID, projectID); err != nil {
		handleError(w, err)
		return
	}

	response.NoContent(w)
}

func (h *ProjectHandler) ListTasks(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	page, limit, fields := parsePaginationParams(r)

	var status *domain.TaskStatus
	if rawStatus := r.URL.Query().Get("status"); rawStatus != "" {
		parsedStatus, ok := domain.ParseTaskStatus(rawStatus)
		if !ok {
			fields.Add("status", "must be one of todo, in_progress, done")
		} else {
			status = &parsedStatus
		}
	}

	var assigneeID *uuid.UUID
	if rawAssignee := r.URL.Query().Get("assignee"); rawAssignee != "" {
		parsedAssignee, err := parseUUID(rawAssignee)
		if err != nil {
			fields.Add("assignee", "must be a valid UUID")
		} else {
			assigneeID = &parsedAssignee
		}
	}

	if fields.HasAny() {
		response.Validation(w, fields)
		return
	}

	tasks, pagination, err := h.tasks.List(r.Context(), currentUser(r).ID, projectID, domain.TaskFilters{
		Status:     status,
		AssigneeID: assigneeID,
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		handleError(w, err)
		return
	}

	taskResponses := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		taskResponses = append(taskResponses, toTaskResponse(task))
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"tasks":      taskResponses,
		"pagination": pagination,
	})
}

func (h *ProjectHandler) CreateTask(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	var request createTaskRequest
	if err := decodeJSON(r, &request); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var assigneeID *uuid.UUID
	if request.AssigneeID != nil && *request.AssigneeID != "" {
		parsedAssignee, err := parseUUID(*request.AssigneeID)
		if err != nil {
			response.Validation(w, validation.Errors{"assignee_id": "must be a valid UUID"})
			return
		}
		assigneeID = &parsedAssignee
	}

	task, err := h.tasks.Create(r.Context(), currentUser(r).ID, projectID, service.CreateTaskInput{
		Title:       request.Title,
		Description: request.Description,
		Priority:    request.Priority,
		AssigneeID:  assigneeID,
		DueDate:     request.DueDate,
	})
	if err != nil {
		handleError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, toTaskResponse(task))
}

func (h *ProjectHandler) Stats(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	stats, err := h.projects.Stats(r.Context(), currentUser(r).ID, projectID)
	if err != nil {
		handleError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, stats)
}
