package service

import (
	"context"
	"errors"

	"github.com/piyus/taskflow-piyus/backend/internal/domain"
	"github.com/piyus/taskflow-piyus/backend/internal/repository"
	"github.com/piyus/taskflow-piyus/backend/internal/validation"

	"github.com/google/uuid"
)

type ProjectService struct {
	projects *repository.ProjectRepository
	tasks    *repository.TaskRepository
}

type CreateProjectInput struct {
	Name        string
	Description string
}

type UpdateProjectInput struct {
	Name        validation.OptionalString
	Description validation.OptionalString
}

func NewProjectService(projects *repository.ProjectRepository, tasks *repository.TaskRepository) *ProjectService {
	return &ProjectService{
		projects: projects,
		tasks:    tasks,
	}
}

func (s *ProjectService) List(ctx context.Context, userID uuid.UUID, page, limit int) ([]domain.Project, domain.Pagination, error) {
	page, limit = validation.Pagination(page, limit)

	projects, total, err := s.projects.ListAccessible(ctx, userID, page, limit)
	if err != nil {
		return nil, domain.Pagination{}, err
	}

	return projects, buildPagination(page, limit, total), nil
}

func (s *ProjectService) Create(ctx context.Context, userID uuid.UUID, input CreateProjectInput) (domain.Project, error) {
	fields := validation.Errors{}
	if !validation.Required(input.Name) {
		fields.Add("name", "is required")
	}
	if fields.HasAny() {
		return domain.Project{}, validation.NewError(fields)
	}

	var description *string
	if value := validation.NormalizeText(input.Description); value != "" {
		description = &value
	}

	project := domain.Project{
		ID:          uuid.New(),
		Name:        validation.NormalizeText(input.Name),
		Description: description,
		OwnerID:     userID,
	}

	if err := s.projects.Create(ctx, &project); err != nil {
		return domain.Project{}, err
	}

	return project, nil
}

func (s *ProjectService) Get(ctx context.Context, userID, projectID uuid.UUID) (domain.Project, []domain.Task, error) {
	project, err := s.projects.GetAccessibleByID(ctx, projectID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			if _, lookupErr := s.projects.GetByID(ctx, projectID); lookupErr == nil {
				return domain.Project{}, nil, domain.ErrForbidden
			}
		}
		return domain.Project{}, nil, err
	}

	tasks, err := s.tasks.ListAllByProject(ctx, projectID)
	if err != nil {
		return domain.Project{}, nil, err
	}

	return project, tasks, nil
}

func (s *ProjectService) Update(ctx context.Context, userID, projectID uuid.UUID, input UpdateProjectInput) (domain.Project, error) {
	project, err := s.projects.GetByID(ctx, projectID)
	if err != nil {
		return domain.Project{}, err
	}

	if project.OwnerID != userID {
		return domain.Project{}, domain.ErrForbidden
	}

	fields := validation.Errors{}
	if !input.Name.Set && !input.Description.Set {
		fields.Add("body", "at least one field is required")
	}

	if input.Name.Set {
		if !input.Name.Valid || !validation.Required(input.Name.Value) {
			fields.Add("name", "is required")
		} else {
			project.Name = validation.NormalizeText(input.Name.Value)
		}
	}

	if input.Description.Set {
		if !input.Description.Valid || validation.NormalizeText(input.Description.Value) == "" {
			project.Description = nil
		} else {
			description := validation.NormalizeText(input.Description.Value)
			project.Description = &description
		}
	}

	if fields.HasAny() {
		return domain.Project{}, validation.NewError(fields)
	}

	if err := s.projects.Update(ctx, &project); err != nil {
		return domain.Project{}, err
	}

	return project, nil
}

func (s *ProjectService) Delete(ctx context.Context, userID, projectID uuid.UUID) error {
	project, err := s.projects.GetByID(ctx, projectID)
	if err != nil {
		return err
	}

	if project.OwnerID != userID {
		return domain.ErrForbidden
	}

	return s.projects.Delete(ctx, projectID)
}

func (s *ProjectService) Stats(ctx context.Context, userID, projectID uuid.UUID) (domain.ProjectStats, error) {
	if _, err := s.projects.GetAccessibleByID(ctx, projectID, userID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			if _, lookupErr := s.projects.GetByID(ctx, projectID); lookupErr == nil {
				return domain.ProjectStats{}, domain.ErrForbidden
			}
		}
		return domain.ProjectStats{}, err
	}

	return s.tasks.ProjectStats(ctx, projectID)
}

func buildPagination(page, limit, total int) domain.Pagination {
	totalPages := total / limit
	if total%limit != 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}

	return domain.Pagination{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}
}
