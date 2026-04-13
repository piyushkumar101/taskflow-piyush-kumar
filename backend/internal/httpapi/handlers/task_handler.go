package handlers

import (
	"net/http"

	"github.com/piyus/taskflow-piyus/backend/internal/httpapi/response"
	"github.com/piyus/taskflow-piyus/backend/internal/service"
	"github.com/piyus/taskflow-piyus/backend/internal/validation"

	"github.com/go-chi/chi/v5"
)

type TaskHandler struct {
	tasks *service.TaskService
}

type updateTaskRequest struct {
	Title       validation.OptionalString `json:"title"`
	Description validation.OptionalString `json:"description"`
	Status      validation.OptionalString `json:"status"`
	Priority    validation.OptionalString `json:"priority"`
	AssigneeID  validation.OptionalUUID   `json:"assignee_id"`
	DueDate     validation.OptionalDate   `json:"due_date"`
}

func NewTaskHandler(taskService *service.TaskService) *TaskHandler {
	return &TaskHandler{tasks: taskService}
}

func (h *TaskHandler) Update(w http.ResponseWriter, r *http.Request) {
	taskID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	var request updateTaskRequest
	if err := decodeJSON(r, &request); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	task, err := h.tasks.Update(r.Context(), currentUser(r).ID, taskID, service.UpdateTaskInput{
		Title:       request.Title,
		Description: request.Description,
		Status:      request.Status,
		Priority:    request.Priority,
		AssigneeID:  request.AssigneeID,
		DueDate:     request.DueDate,
	})
	if err != nil {
		handleError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, toTaskResponse(task))
}

func (h *TaskHandler) Delete(w http.ResponseWriter, r *http.Request) {
	taskID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	if err := h.tasks.Delete(r.Context(), currentUser(r).ID, taskID); err != nil {
		handleError(w, err)
		return
	}

	response.NoContent(w)
}
