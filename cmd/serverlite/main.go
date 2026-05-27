package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"serverlite/internal/api"
	"serverlite/internal/audit"
	"serverlite/internal/auth"
	"serverlite/internal/service/docker"
	"serverlite/internal/service/nginx"
	"serverlite/internal/service/systemd"
	sqlitestore "serverlite/internal/store/sqlite"
	"serverlite/internal/webui"
)

var version = "dev"

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("serverlite", flag.ContinueOnError)
	addr := flags.String("addr", envOr("SERVERLITE_LISTEN", "127.0.0.1:8443"), "HTTP/HTTPS 监听地址")
	dbPath := flags.String("db", envOr("SERVERLITE_DB", "serverlite.sqlite3"), "SQLite 数据库路径")
	tlsCert := flags.String("tls-cert", os.Getenv("SERVERLITE_TLS_CERT"), "TLS 证书路径（PEM）")
	tlsKey := flags.String("tls-key", os.Getenv("SERVERLITE_TLS_KEY"), "TLS 私钥路径（PEM）")
	insecureCookies := flags.Bool("insecure-cookies", false, "禁用 cookie 的 Secure 属性，仅供本地 HTTP 调试")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if envBool("SERVERLITE_INSECURE_COOKIES") {
		*insecureCookies = true
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	useTLS, err := decideTLSMode(*addr, *tlsCert, *tlsKey)
	if err != nil {
		return err
	}
	// TLS 监听场景下默认不允许 Secure=false（除非用户明确加 -insecure-cookies）。
	if !useTLS && !*insecureCookies {
		// HTTP 模式但用户没主动加 -insecure-cookies：自动关闭 Secure，避免浏览器丢 cookie。
		*insecureCookies = true
	}

	store, err := sqlitestore.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			logger.Error("close sqlite store", "error", err)
		}
	}()

	sessionTTL := parseDurationEnv("SERVERLITE_SESSION_TTL", 24*time.Hour)
	sessions := auth.NewSessionManager(auth.SessionManagerConfig{TTL: sessionTTL})
	defer sessions.Close()

	dialer := auth.NewSSHDialer(store)
	throttle := auth.NewLoginThrottle(auth.LoginThrottleConfig{})
	localAuth := auth.NewLocalAuthenticator(os.Getenv("SERVERLITE_ADMIN_PASSWORD"))
	if !localAuth.Enabled() {
		logger.Warn("local mode disabled", "hint", "set SERVERLITE_ADMIN_PASSWORD to enable Tab 2 login")
	}

	auditService := audit.NewService(audit.ServiceConfig{
		Store:  store.Audit(),
		Logger: logger,
	})
	systemdService := newSystemdService(logger)
	dockerService := newDockerService(logger)
	nginxService := newNginxService(logger)

	if *insecureCookies {
		logger.Warn("insecure cookies enabled, use only for local HTTP dev")
	}
	uiHandler, err := webui.Handler()
	if err != nil {
		return err
	}

	root := chi.NewRouter()
	root.Use(securityHeadersMiddleware(useTLS))
	root.Mount("/api/v1", api.NewRouter(api.Config{
		Logger:             logger,
		Version:            version,
		Sessions:           sessions,
		Dialer:             dialer,
		LocalAuthenticator: localAuth,
		LoginThrottle:      throttle,
		HostStore:          store,
		AuditService:       auditService,
		SystemdService:     systemdService,
		DockerService:      dockerService,
		NginxService:       nginxService,
		InsecureCookies:    *insecureCookies,
	}))
	root.NotFound(uiHandler.ServeHTTP)

	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, PreferServerCipherSuites: true}
	server := &http.Server{
		Addr:              *addr,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
		TLSConfig:         tlsConfig,
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server starting", "addr", *addr, "version", version, "tls", useTLS)
		if useTLS {
			errCh <- server.ListenAndServeTLS(*tlsCert, *tlsKey)
		} else {
			errCh <- server.ListenAndServe()
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		logger.Info("server shutting down")
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// decideTLSMode 校验监听地址与 TLS 配置；非 loopback 地址必须启用 TLS，
// 除非 SERVERLITE_ALLOW_PLAINTEXT=1（仅限本地实验）。
func decideTLSMode(addr, certPath, keyPath string) (bool, error) {
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return false, fmt.Errorf("invalid listen addr %q: %w", addr, err)
	}
	loopback := isLoopbackHost(host)
	allowPlain := envBool("SERVERLITE_ALLOW_PLAINTEXT")
	hasTLS := certPath != "" && keyPath != ""

	if hasTLS {
		// 同时提供了证书和私钥：信任用户的显式选择，启用 TLS。
		return true, nil
	}
	if loopback {
		// 本地回环：允许明文，便于开发。
		return false, nil
	}
	if allowPlain {
		// 非回环但显式 opt-out：允许明文，提醒风险。
		return false, nil
	}
	return false, fmt.Errorf("refusing to start: listening on %q without TLS exposes SSH credentials in clear text; provide -tls-cert/-tls-key or set SERVERLITE_ALLOW_PLAINTEXT=1 to override", addr)
}

func isLoopbackHost(host string) bool {
	host = strings.Trim(host, "[]")
	switch host {
	case "", "127.0.0.1", "::1", "localhost":
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func securityHeadersMiddleware(useTLS bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "no-referrer")
			if useTLS {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func newSystemdService(logger *slog.Logger) *systemd.Service {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("SERVERLITE_SYSTEMD_MODE")))
	if mode == "fixture" {
		logger.Info("systemd lister using fixture data", "reason", "SERVERLITE_SYSTEMD_MODE=fixture")
		return systemd.NewService(systemd.NewFixtureLister())
	}
	lister, err := systemd.NewSystemctlLister()
	if err != nil {
		logger.Warn("systemctl unavailable, falling back to fixture lister", "error", err)
		return systemd.NewService(systemd.NewFixtureLister())
	}
	logger.Info("systemd lister using systemctl")
	return systemd.NewService(lister)
}

func newDockerService(logger *slog.Logger) *docker.Service {
	lister := docker.DetectLister(logger)
	return docker.NewService(lister)
}

func newNginxService(logger *slog.Logger) *nginx.Service {
	lister := nginx.DetectLister(logger)
	return nginx.NewService(lister)
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return value == "1" || value == "true" || value == "yes"
}

func parseDurationEnv(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
