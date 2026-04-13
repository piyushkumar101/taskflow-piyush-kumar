package validation

import (
	"strings"
)

type Errors map[string]string

func (e Errors) Add(field, message string) {
	if _, exists := e[field]; !exists {
		e[field] = message
	}
}

func (e Errors) HasAny() bool {
	return len(e) > 0
}

type Error struct {
	Fields Errors
}

func (e *Error) Error() string {
	return "validation failed"
}

func NewError(fields Errors) *Error {
	return &Error{Fields: fields}
}

func Required(value string) bool {
	return strings.TrimSpace(value) != ""
}

func NormalizeEmail(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func NormalizeText(value string) string {
	return strings.TrimSpace(value)
}

func Pagination(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}
