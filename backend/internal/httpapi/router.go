package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/piyus/taskflow-piyus/backend/internal/auth"
	"github.com/piyus/taskflow-piyus/backend/internal/httpapi/handlers"
	httpmiddleware "github.com/piyus/taskflow-piyus/backend/internal/httpapi/middleware"

	"github.com/go-chi/chi/v5"
)

type Dependencies struct {
	Logger         *slog.Logger
	JWTManager     auth.JWTManager
	AuthHandler    *handlers.AuthHandler
	ProjectHandler *handlers.ProjectHandler
	TaskHandler    *handlers.TaskHandler
}

func NewRouter(deps Dependencies) http.Handler {
	router := chi.NewRouter()

	router.Use(httpmiddleware.Recover(deps.Logger))
	router.Use(httpmiddleware.Logging(deps.Logger))

	router.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	router.Route("/auth", func(r chi.Router) {
		r.Post("/register", deps.AuthHandler.Register)
		r.Post("/login", deps.AuthHandler.Login)
	})

	router.Group(func(r chi.Router) {
		r.Use(httpmiddleware.Authenticate(deps.JWTManager))

		r.Route("/projects", func(projects chi.Router) {
			projects.Get("/", deps.ProjectHandler.List)
			projects.Post("/", deps.ProjectHandler.Create)
			projects.Get("/{id}", deps.ProjectHandler.Get)
			projects.Patch("/{id}", deps.ProjectHandler.Update)
			projects.Delete("/{id}", deps.ProjectHandler.Delete)
			projects.Get("/{id}/tasks", deps.ProjectHandler.ListTasks)
			projects.Post("/{id}/tasks", deps.ProjectHandler.CreateTask)
			projects.Get("/{id}/stats", deps.ProjectHandler.Stats)
		})

		r.Route("/tasks", func(tasks chi.Router) {
			tasks.Patch("/{id}", deps.TaskHandler.Update)
			tasks.Delete("/{id}", deps.TaskHandler.Delete)
		})
	})

	return router
}
