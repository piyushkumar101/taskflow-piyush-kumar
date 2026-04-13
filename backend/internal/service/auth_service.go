package service

import (
	"context"
	"errors"
	"strings"

	"github.com/piyus/taskflow-piyus/backend/internal/auth"
	"github.com/piyus/taskflow-piyus/backend/internal/domain"
	"github.com/piyus/taskflow-piyus/backend/internal/repository"
	"github.com/piyus/taskflow-piyus/backend/internal/validation"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type AuthService struct {
	users      *repository.UserRepository
	jwtManager auth.JWTManager
}

type RegisterInput struct {
	Name     string
	Email    string
	Password string
}

type LoginInput struct {
	Email    string
	Password string
}

func NewAuthService(users *repository.UserRepository, jwtManager auth.JWTManager) *AuthService {
	return &AuthService{
		users:      users,
		jwtManager: jwtManager,
	}
}

func (s *AuthService) Register(ctx context.Context, input RegisterInput) (domain.User, string, error) {
	fields := validation.Errors{}

	if !validation.Required(input.Name) {
		fields.Add("name", "is required")
	}
	if !validation.Required(input.Email) {
		fields.Add("email", "is required")
	}
	if !validation.Required(input.Password) {
		fields.Add("password", "is required")
	} else if len(strings.TrimSpace(input.Password)) < 8 {
		fields.Add("password", "must be at least 8 characters")
	}

	if fields.HasAny() {
		return domain.User{}, "", validation.NewError(fields)
	}

	passwordHash, err := auth.HashPassword(input.Password)
	if err != nil {
		return domain.User{}, "", err
	}

	user := domain.User{
		ID:           uuid.New(),
		Name:         validation.NormalizeText(input.Name),
		Email:        validation.NormalizeEmail(input.Email),
		PasswordHash: passwordHash,
	}

	if err := s.users.Create(ctx, &user); err != nil {
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23505" {
			return domain.User{}, "", validation.NewError(validation.Errors{
				"email": "already exists",
			})
		}
		return domain.User{}, "", err
	}

	token, err := s.jwtManager.Generate(user.ID, user.Email)
	if err != nil {
		return domain.User{}, "", err
	}

	return user, token, nil
}

func (s *AuthService) Login(ctx context.Context, input LoginInput) (domain.User, string, error) {
	fields := validation.Errors{}

	if !validation.Required(input.Email) {
		fields.Add("email", "is required")
	}
	if !validation.Required(input.Password) {
		fields.Add("password", "is required")
	}
	if fields.HasAny() {
		return domain.User{}, "", validation.NewError(fields)
	}

	user, err := s.users.GetByEmail(ctx, validation.NormalizeEmail(input.Email))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.User{}, "", domain.ErrUnauthorized
		}
		return domain.User{}, "", err
	}

	if err := auth.ComparePassword(user.PasswordHash, input.Password); err != nil {
		return domain.User{}, "", domain.ErrUnauthorized
	}

	token, err := s.jwtManager.Generate(user.ID, user.Email)
	if err != nil {
		return domain.User{}, "", err
	}

	return user, token, nil
}
