package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID           uuid.UUID
	Name         string
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

type Project struct {
	ID          uuid.UUID
	Name        string
	Description *string
	OwnerID     uuid.UUID
	CreatedAt   time.Time
}

type TaskStatus string

const (
	TaskStatusTodo       TaskStatus = "todo"
	TaskStatusInProgress TaskStatus = "in_progress"
	TaskStatusDone       TaskStatus = "done"
)

type TaskPriority string

const (
	TaskPriorityLow    TaskPriority = "low"
	TaskPriorityMedium TaskPriority = "medium"
	TaskPriorityHigh   TaskPriority = "high"
)

type Task struct {
	ID          uuid.UUID
	Title       string
	Description *string
	Status      TaskStatus
	Priority    TaskPriority
	ProjectID   uuid.UUID
	CreatorID   uuid.UUID
	AssigneeID  *uuid.UUID
	DueDate     *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type TaskFilters struct {
	Status     *TaskStatus
	AssigneeID *uuid.UUID
	Page       int
	Limit      int
}

type Pagination struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

type AssigneeStats struct {
	UserID *uuid.UUID `json:"user_id"`
	Name   string     `json:"name"`
	Count  int        `json:"count"`
}

type ProjectStats struct {
	ByStatus   map[TaskStatus]int `json:"by_status"`
	ByAssignee []AssigneeStats    `json:"by_assignee"`
}

func ParseTaskStatus(value string) (TaskStatus, bool) {
	normalized := TaskStatus(strings.TrimSpace(value))
	switch normalized {
	case TaskStatusTodo, TaskStatusInProgress, TaskStatusDone:
		return normalized, true
	default:
		return "", false
	}
}

func ParseTaskPriority(value string) (TaskPriority, bool) {
	normalized := TaskPriority(strings.TrimSpace(value))
	switch normalized {
	case TaskPriorityLow, TaskPriorityMedium, TaskPriorityHigh:
		return normalized, true
	default:
		return "", false
	}
}
