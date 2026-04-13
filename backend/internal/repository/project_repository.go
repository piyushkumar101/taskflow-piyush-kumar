package repository

import (
	"context"
	"errors"

	"github.com/piyus/taskflow-piyus/backend/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProjectRepository struct {
	db *pgxpool.Pool
}

func NewProjectRepository(db *pgxpool.Pool) *ProjectRepository {
	return &ProjectRepository{db: db}
}

func (r *ProjectRepository) ListAccessible(ctx context.Context, userID uuid.UUID, page, limit int) ([]domain.Project, int, error) {
	countQuery := `
		SELECT COUNT(*)
		FROM projects p
		WHERE p.owner_id = $1
		   OR EXISTS (
		       SELECT 1
		       FROM tasks t
		       WHERE t.project_id = p.id
		         AND t.assignee_id = $1
		   )
	`

	var total int
	if err := r.db.QueryRow(ctx, countQuery, userID).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT p.id, p.name, p.description, p.owner_id, p.created_at
		FROM projects p
		WHERE p.owner_id = $1
		   OR EXISTS (
		       SELECT 1
		       FROM tasks t
		       WHERE t.project_id = p.id
		         AND t.assignee_id = $1
		   )
		ORDER BY p.created_at DESC
		LIMIT $2 OFFSET $3
	`

	offset := (page - 1) * limit
	rows, err := r.db.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var projects []domain.Project
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, 0, err
		}
		projects = append(projects, project)
	}

	if rows.Err() != nil {
		return nil, 0, rows.Err()
	}

	return projects, total, nil
}

func (r *ProjectRepository) Create(ctx context.Context, project *domain.Project) error {
	query := `
		INSERT INTO projects (id, name, description, owner_id)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at
	`

	return r.db.QueryRow(ctx, query, project.ID, project.Name, project.Description, project.OwnerID).Scan(&project.CreatedAt)
}

func (r *ProjectRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Project, error) {
	query := `
		SELECT id, name, description, owner_id, created_at
		FROM projects
		WHERE id = $1
	`

	project, err := scanProject(r.db.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Project{}, domain.ErrNotFound
	}
	return project, err
}

func (r *ProjectRepository) GetAccessibleByID(ctx context.Context, projectID, userID uuid.UUID) (domain.Project, error) {
	query := `
		SELECT p.id, p.name, p.description, p.owner_id, p.created_at
		FROM projects p
		WHERE p.id = $1
		  AND (
		      p.owner_id = $2
		      OR EXISTS (
		          SELECT 1
		          FROM tasks t
		          WHERE t.project_id = p.id
		            AND t.assignee_id = $2
		      )
		  )
	`

	project, err := scanProject(r.db.QueryRow(ctx, query, projectID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Project{}, domain.ErrNotFound
	}
	return project, err
}

func (r *ProjectRepository) Update(ctx context.Context, project *domain.Project) error {
	query := `
		UPDATE projects
		SET name = $2, description = $3
		WHERE id = $1
		RETURNING created_at
	`

	return r.db.QueryRow(ctx, query, project.ID, project.Name, project.Description).Scan(&project.CreatedAt)
}

func (r *ProjectRepository) Delete(ctx context.Context, id uuid.UUID) error {
	commandTag, err := r.db.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if commandTag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanProject(row pgx.Row) (domain.Project, error) {
	var project domain.Project
	err := row.Scan(&project.ID, &project.Name, &project.Description, &project.OwnerID, &project.CreatedAt)
	return project, err
}
