package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/piyus/taskflow-piyus/backend/internal/auth"
	"github.com/piyus/taskflow-piyus/backend/internal/config"
	"github.com/piyus/taskflow-piyus/backend/internal/database"
	"github.com/piyus/taskflow-piyus/backend/internal/httpapi"
	"github.com/piyus/taskflow-piyus/backend/internal/httpapi/handlers"
	"github.com/piyus/taskflow-piyus/backend/internal/repository"
	"github.com/piyus/taskflow-piyus/backend/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	cfg    config.Config
	logger *slog.Logger
	db     *pgxpool.Pool
	server *http.Server
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*App, error) {
	db, err := connectWithRetry(ctx, cfg, logger)
	if err != nil {
		return nil, err
	}

	if err := database.RunMigrations(cfg.Database.URL); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	if cfg.Auth.AutoSeed {
		if err := database.RunSeed(ctx, db); err != nil {
			db.Close()
			return nil, fmt.Errorf("seed database: %w", err)
		}
	}

	userRepo := repository.NewUserRepository(db)
	projectRepo := repository.NewProjectRepository(db)
	taskRepo := repository.NewTaskRepository(db)

	jwtManager := auth.NewJWTManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.JWTTTL)

	authService := service.NewAuthService(userRepo, jwtManager)
	projectService := service.NewProjectService(projectRepo, taskRepo)
	taskService := service.NewTaskService(projectRepo, taskRepo, userRepo)

	router := httpapi.NewRouter(httpapi.Dependencies{
		Logger:         logger,
		JWTManager:     jwtManager,
		AuthHandler:    handlers.NewAuthHandler(authService),
		ProjectHandler: handlers.NewProjectHandler(projectService, taskService),
		TaskHandler:    handlers.NewTaskHandler(taskService),
	})

	server := &http.Server{
		Addr:              ":" + cfg.Server.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return &App{
		cfg:    cfg,
		logger: logger,
		db:     db,
		server: server,
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		a.logger.Info("http server starting", slog.String("addr", a.server.Addr))
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		a.logger.Info("graceful shutdown started")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := a.server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}

	a.db.Close()
	a.logger.Info("graceful shutdown finished")
	return nil
}

func connectWithRetry(ctx context.Context, cfg config.Config, logger *slog.Logger) (*pgxpool.Pool, error) {
	var lastErr error

	for attempt := 1; attempt <= 10; attempt++ {
		db, err := database.Connect(ctx, cfg.Database.URL, cfg.Database.MaxConnections)
		if err == nil {
			return db, nil
		}

		lastErr = err
		logger.Warn("database connection attempt failed",
			slog.Int("attempt", attempt),
			slog.String("error", err.Error()),
		)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}

	return nil, fmt.Errorf("connect to database after retries: %w", lastErr)
}
