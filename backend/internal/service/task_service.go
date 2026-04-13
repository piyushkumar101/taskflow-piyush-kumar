package service

import (
	"context"
	"errors"
	"time"

	"github.com/piyus/taskflow-piyus/backend/internal/domain"
	"github.com/piyus/taskflow-piyus/backend/internal/repository"
	"github.com/piyus/taskflow-piyus/backend/internal/validation"

	"github.com/google/uuid"
)

type TaskService struct {
	projects *repository.ProjectRepository
	tasks    *repository.TaskRepository
	users    *repository.UserRepository
}

type CreateTaskInput struct {
	Title       string
	Description string
	Priority    string
	AssigneeID  *uuid.UUID
	DueDate     *string
}

type UpdateTaskInput struct {
	Title       validation.OptionalString
	Description validation.OptionalString
	Status      validation.OptionalString
	Priority    validation.OptionalString
	AssigneeID  validation.OptionalUUID
	DueDate     validation.OptionalDate
}

func NewTaskService(projects *repository.ProjectRepository, tasks *repository.TaskRepository, users *repository.UserRepository) *TaskService {
	return &TaskService{
		projects: projects,
		tasks:    tasks,
		users:    users,
	}
}

func (s *TaskService) List(ctx context.Context, userID, projectID uuid.UUID, filters domain.TaskFilters) ([]domain.Task, domain.Pagination, error) {
	page, limit := validation.Pagination(filters.Page, filters.Limit)
	filters.Page = page
	filters.Limit = limit

	if _, err := s.projects.GetAccessibleByID(ctx, projectID, userID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			if _, lookupErr := s.projects.GetByID(ctx, projectID); lookupErr == nil {
				return nil, domain.Pagination{}, domain.ErrForbidden
			}
		}
		return nil, domain.Pagination{}, err
	}

	tasks, total, err := s.tasks.ListByProject(ctx, projectID, filters)
	if err != nil {
		return nil, domain.Pagination{}, err
	}

	return tasks, buildPagination(page, limit, total), nil
}

func (s *TaskService) Create(ctx context.Context, userID, projectID uuid.UUID, input CreateTaskInput) (domain.Task, error) {
	project, err := s.projects.GetByID(ctx, projectID)
	if err != nil {
		return domain.Task{}, err
	}

	if project.OwnerID != userID {
		return domain.Task{}, domain.ErrForbidden
	}

	fields := validation.Errors{}
	if !validation.Required(input.Title) {
		fields.Add("title", "is required")
	}

	priority := domain.TaskPriorityMedium
	if input.Priority != "" {
		parsedPriority, ok := domain.ParseTaskPriority(input.Priority)
		if !ok {
			fields.Add("priority", "must be one of low, medium, high")
		} else {
			priority = parsedPriority
		}
	}

	var description *string
	if value := validation.NormalizeText(input.Description); value != "" {
		description = &value
	}

	var dueDate *time.Time
	if input.DueDate != nil {
		parsedDate, err := time.Parse("2006-01-02", *input.DueDate)
		if err != nil {
			fields.Add("due_date", "must be in YYYY-MM-DD format")
		} else {
			dueDate = &parsedDate
		}
	}

	if input.AssigneeID != nil {
		exists, err := s.users.ExistsByID(ctx, *input.AssigneeID)
		if err != nil {
			return domain.Task{}, err
		}
		if !exists {
			fields.Add("assignee_id", "must reference an existing user")
		}
	}

	if fields.HasAny() {
		return domain.Task{}, validation.NewError(fields)
	}

	task := domain.Task{
		ID:          uuid.New(),
		Title:       validation.NormalizeText(input.Title),
		Description: description,
		Status:      domain.TaskStatusTodo,
		Priority:    priority,
		ProjectID:   projectID,
		CreatorID:   userID,
		AssigneeID:  input.AssigneeID,
		DueDate:     dueDate,
	}

	if err := s.tasks.Create(ctx, &task); err != nil {
		return domain.Task{}, err
	}

	return task, nil
}

func (s *TaskService) Update(ctx context.Context, userID, taskID uuid.UUID, input UpdateTaskInput) (domain.Task, error) {
	task, err := s.tasks.GetByID(ctx, taskID)
	if err != nil {
		return domain.Task{}, err
	}

	project, err := s.projects.GetByID(ctx, task.ProjectID)
	if err != nil {
		return domain.Task{}, err
	}

	isOwner := project.OwnerID == userID
	isCreator := task.CreatorID == userID
	isAssignee := task.AssigneeID != nil && *task.AssigneeID == userID

	if !isOwner && !isCreator && !isAssignee {
		return domain.Task{}, domain.ErrForbidden
	}

	fields := validation.Errors{}
	if !input.Title.Set && !input.Description.Set && !input.Status.Set && !input.Priority.Set && !input.AssigneeID.Set && !input.DueDate.Set {
		fields.Add("body", "at least one field is required")
	}

	if isAssignee && !isOwner && !isCreator {
		if input.Title.Set || input.Description.Set || input.Priority.Set || input.AssigneeID.Set || input.DueDate.Set {
			return domain.Task{}, domain.ErrForbidden
		}
	}

	if input.Title.Set {
		if !input.Title.Valid || !validation.Required(input.Title.Value) {
			fields.Add("title", "is required")
		} else {
			task.Title = validation.NormalizeText(input.Title.Value)
		}
	}

	if input.Description.Set {
		if !input.Description.Valid || validation.NormalizeText(input.Description.Value) == "" {
			task.Description = nil
		} else {
			description := validation.NormalizeText(input.Description.Value)
			task.Description = &description
		}
	}

	if input.Status.Set {
		if !input.Status.Valid {
			fields.Add("status", "must be one of todo, in_progress, done")
		} else {
			status, ok := domain.ParseTaskStatus(input.Status.Value)
			if !ok {
				fields.Add("status", "must be one of todo, in_progress, done")
			} else {
				task.Status = status
			}
		}
	}

	if input.Priority.Set {
		if !input.Priority.Valid {
			fields.Add("priority", "must be one of low, medium, high")
		} else {
			priority, ok := domain.ParseTaskPriority(input.Priority.Value)
			if !ok {
				fields.Add("priority", "must be one of low, medium, high")
			} else {
				task.Priority = priority
			}
		}
	}

	if input.AssigneeID.Set {
		if !input.AssigneeID.Valid {
			task.AssigneeID = nil
		} else {
			exists, err := s.users.ExistsByID(ctx, input.AssigneeID.Value)
			if err != nil {
				return domain.Task{}, err
			}
			if !exists {
				fields.Add("assignee_id", "must reference an existing user")
			} else {
				assigneeID := input.AssigneeID.Value
				task.AssigneeID = &assigneeID
			}
		}
	}

	if input.DueDate.Set {
		if !input.DueDate.Valid {
			task.DueDate = nil
		} else {
			dueDate := input.DueDate.Value
			task.DueDate = &dueDate
		}
	}

	if fields.HasAny() {
		return domain.Task{}, validation.NewError(fields)
	}

	if err := s.tasks.Update(ctx, &task); err != nil {
		return domain.Task{}, err
	}

	return task, nil
}

func (s *TaskService) Delete(ctx context.Context, userID, taskID uuid.UUID) error {
	task, err := s.tasks.GetByID(ctx, taskID)
	if err != nil {
		return err
	}

	project, err := s.projects.GetByID(ctx, task.ProjectID)
	if err != nil {
		return err
	}

	if project.OwnerID != userID && task.CreatorID != userID {
		return domain.ErrForbidden
	}

	return s.tasks.Delete(ctx, taskID)
}
