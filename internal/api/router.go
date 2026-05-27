package api

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"

	"serverlite/internal/audit"
	"serverlite/internal/auth"
	"serverlite/internal/service/docker"
	"serverlite/internal/service/nginx"
	"serverlite/internal/service/systemd"
)

// Config 保存 API 路由初始化所需的依赖。
type Config struct {
	Logger             *slog.Logger
	Version            string
	Sessions           *auth.SessionManager
	Dialer             *auth.SSHDialer
	LocalAuthenticator *auth.LocalAuthenticator
	LoginThrottle      *auth.LoginThrottle
	HostStore          auth.HostStore
	AuditService       *audit.Service
	SystemdService     *systemd.Service
	DockerService      *docker.Service
	NginxService       *nginx.Service
	// InsecureCookies 在本地 HTTP 调试时置为 true，会关闭 cookie 的 Secure 属性。
	InsecureCookies bool
}

// NewRouter 创建 `/api/v1` 下的 HTTP API 路由。
func NewRouter(config Config) http.Handler {
	logger := config.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	version := config.Version
	if version == "" {
		version = "dev"
	}
	CookieSecure = !config.InsecureCookies

	authHandler := NewAuthHandler(AuthHandlerConfig{
		Sessions:     config.Sessions,
		Dialer:       config.Dialer,
		Local:        config.LocalAuthenticator,
		Throttle:     config.LoginThrottle,
		AuditService: config.AuditService,
		Logger:       logger,
	})
	hostsHandler := NewHostsHandler(config.HostStore, config.AuditService, logger)
	auditHandler := NewAuditHandler(config.AuditService)
	servicesHandler := NewServicesHandler(config.SystemdService, config.AuditService, logger)
	dockerHandler := NewDockerHandler(config.DockerService, config.AuditService, logger)
	nginxHandler := NewNginxHandler(config.NginxService, config.AuditService, logger)

	router := chi.NewRouter()
	router.Use(recoverPanic(logger))
	router.Use(requestLog(logger))
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "资源不存在", nil)
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "HTTP 方法不允许", nil)
	})

	router.Get("/health", HealthHandler(version))
	router.Get("/openapi.json", OpenAPIHandler(version))
	router.Get("/swagger", SwaggerUIHandler())
	router.Get("/auth/local-status", authHandler.LocalModeStatus)
	router.Post("/auth/login", authHandler.Login)

	router.Group(func(protected chi.Router) {
		protected.Use(RequireAuth(config.Sessions))
		protected.Post("/auth/logout", authHandler.Logout)
		protected.Get("/auth/me", authHandler.Me)

		protected.Get("/hosts", hostsHandler.List)
		protected.Post("/hosts", hostsHandler.Create)
		protected.Patch("/hosts/{id}", hostsHandler.Update)
		protected.Delete("/hosts/{id}", hostsHandler.Delete)

		protected.Get("/audit/events", auditHandler.List)
		protected.Get("/services", servicesHandler.List)
		protected.Get("/services/{name}", servicesHandler.Get)
		protected.Post("/services/{name}/start", servicesHandler.Start)
		protected.Post("/services/{name}/stop", servicesHandler.Stop)
		protected.Post("/services/{name}/restart", servicesHandler.Restart)

		protected.Get("/docker/containers", dockerHandler.List)
		protected.Get("/docker/containers/{id}", dockerHandler.Get)
		protected.Get("/docker/containers/{id}/logs", dockerHandler.Logs)
		protected.Post("/docker/containers/{id}/start", dockerHandler.Start)
		protected.Post("/docker/containers/{id}/stop", dockerHandler.Stop)
		protected.Post("/docker/containers/{id}/restart", dockerHandler.Restart)
		protected.Delete("/docker/containers/{id}", dockerHandler.Delete)

		protected.Get("/nginx/sites", nginxHandler.List)
		protected.Get("/nginx/sites/{filename}/config", nginxHandler.GetConfig)
		protected.Post("/nginx/sites/{filename}/config", nginxHandler.UpdateConfig)
		protected.Delete("/nginx/sites/{filename}", nginxHandler.Delete)
	})

	return router
}
