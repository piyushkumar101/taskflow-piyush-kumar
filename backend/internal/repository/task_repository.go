package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/piyus/taskflow-piyus/backend/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TaskRepository struct {
	db *pgxpool.Pool
}

type scanner interface {
	Scan(dest ...any) error
}

func NewTaskRepository(db *pgxpool.Pool) *TaskRepository {
	return &TaskRepository{db: db}
}

func (r *TaskRepository) ListAllByProject(ctx context.Context, projectID uuid.UUID) ([]domain.Task, error) {
	query := `
		SELECT id, title, description, status, priority, project_id, creator_id, assignee_id, due_date, created_at, updated_at
		FROM tasks
		WHERE project_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.Query(ctx, query, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return collectTasks(rows)
}

func (r *TaskRepository) ListByProject(ctx context.Context, projectID uuid.UUID, filters domain.TaskFilters) ([]domain.Task, int, error) {
	conditions := []string{"project_id = $1"}
	args := []any{projectID}

	if filters.Status != nil {
		args = append(args, *filters.Status)
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}

	if filters.AssigneeID != nil {
		args = append(args, *filters.AssigneeID)
		conditions = append(conditions, fmt.Sprintf("assignee_id = $%d", len(args)))
	}

	whereClause := strings.Join(conditions, " AND ")
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM tasks WHERE %s", whereClause)

	var total int
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, filters.Limit, (filters.Page-1)*filters.Limit)
	query := fmt.Sprintf(`
		SELECT id, title, description, status, priority, project_id, creator_id, assignee_id, due_date, created_at, updated_at
		FROM tasks
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, len(args)-1, len(args))

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	tasks, err := collectTasks(rows)
	if err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

func (r *TaskRepository) Create(ctx context.Context, task *domain.Task) error {
	query := `
		INSERT INTO tasks (id, title, description, status, priority, project_id, creator_id, assignee_id, due_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, title, description, status, priority, project_id, creator_id, assignee_id, due_date, created_at, updated_at
	`

	createdTask, err := scanTask(r.db.QueryRow(
		ctx,
		query,
		task.ID,
		task.Title,
		task.Description,
		task.Status,
		task.Priority,
		task.ProjectID,
		task.CreatorID,
		task.AssigneeID,
		task.DueDate,
	))
	if err != nil {
		return err
	}

	*task = createdTask
	return nil
}

func (r *TaskRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	query := `
		SELECT id, title, description, status, priority, project_id, creator_id, assignee_id, due_date, created_at, updated_at
		FROM tasks
		WHERE id = $1
	`

	task, err := scanTask(r.db.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Task{}, domain.ErrNotFound
	}
	return task, err
}

func (r *TaskRepository) Update(ctx context.Context, task *domain.Task) error {
	query := `
		UPDATE tasks
		SET title = $2,
		    description = $3,
		    status = $4,
		    priority = $5,
		    assignee_id = $6,
		    due_date = $7
		WHERE id = $1
		RETURNING id, title, description, status, priority, project_id, creator_id, assignee_id, due_date, created_at, updated_at
	`

	updatedTask, err := scanTask(r.db.QueryRow(
		ctx,
		query,
		task.ID,
		task.Title,
		task.Description,
		task.Status,
		task.Priority,
		task.AssigneeID,
		task.DueDate,
	))
	if err != nil {
		return err
	}

	*task = updatedTask
	return nil
}

func (r *TaskRepository) Delete(ctx context.Context, id uuid.UUID) error {
	commandTag, err := r.db.Exec(ctx, `DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if commandTag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *TaskRepository) ProjectStats(ctx context.Context, projectID uuid.UUID) (domain.ProjectStats, error) {
	stats := domain.ProjectStats{
		ByStatus: map[domain.TaskStatus]int{
			domain.TaskStatusTodo:       0,
			domain.TaskStatusInProgress: 0,
			domain.TaskStatusDone:       0,
		},
	}

	statusRows, err := r.db.Query(ctx, `
		SELECT status, COUNT(*)
		FROM tasks
		WHERE project_id = $1
		GROUP BY status
	`, projectID)
	if err != nil {
		return domain.ProjectStats{}, err
	}
	defer statusRows.Close()

	for statusRows.Next() {
		var status domain.TaskStatus
		var count int
		if err := statusRows.Scan(&status, &count); err != nil {
			return domain.ProjectStats{}, err
		}
		stats.ByStatus[status] = count
	}

	if statusRows.Err() != nil {
		return domain.ProjectStats{}, statusRows.Err()
	}

	assigneeRows, err := r.db.Query(ctx, `
		SELECT t.assignee_id, COALESCE(u.name, 'Unassigned') AS assignee_name, COUNT(*)
		FROM tasks t
		LEFT JOIN users u ON u.id = t.assignee_id
		WHERE t.project_id = $1
		GROUP BY t.assignee_id, assignee_name
		ORDER BY COUNT(*) DESC, assignee_name ASC
	`, projectID)
	if err != nil {
		return domain.ProjectStats{}, err
	}
	defer assigneeRows.Close()

	for assigneeRows.Next() {
		var assigneeID *uuid.UUID
		var name string
		var count int
		if err := assigneeRows.Scan(&assigneeID, &name, &count); err != nil {
			return domain.ProjectStats{}, err
		}
		stats.ByAssignee = append(stats.ByAssignee, domain.AssigneeStats{
			UserID: assigneeID,
			Name:   name,
			Count:  count,
		})
	}

	if assigneeRows.Err() != nil {
		return domain.ProjectStats{}, assigneeRows.Err()
	}

	return stats, nil
}

func collectTasks(rows pgx.Rows) ([]domain.Task, error) {
	var tasks []domain.Task
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return tasks, nil
}

func scanTask(row scanner) (domain.Task, error) {
	var task domain.Task
	err := row.Scan(
		&task.ID,
		&task.Title,
		&task.Description,
		&task.Status,
		&task.Priority,
		&task.ProjectID,
		&task.CreatorID,
		&task.AssigneeID,
		&task.DueDate,
		&task.CreatedAt,
		&task.UpdatedAt,
	)
	return task, err
}
