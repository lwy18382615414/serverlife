package nginx

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"serverlite/internal/sshctx"
)

// Service 封装 Nginx 虚拟主机配置管理的业务层操作。
type Service struct {
	lister Lister
}

// NewService 创建 Nginx 业务服务实例。
func NewService(lister Lister) *Service {
	return &Service{lister: lister}
}

// ListSites 获取配置的所有站点列表。
func (s *Service) ListSites(ctx context.Context) ([]Site, error) {
	return s.lister.ListSites(ctx)
}

// GetSiteConfig 获取站点的配置文件源码内容。
func (s *Service) GetSiteConfig(ctx context.Context, filename string) (string, error) {
	return s.lister.GetSiteConfig(ctx, filename)
}

// UpdateSiteConfig 更新指定的站点配置内容。
func (s *Service) UpdateSiteConfig(ctx context.Context, filename string, content string) error {
	return s.lister.UpdateSiteConfig(ctx, filename, content)
}

// DeleteSite 删除指定的站点配置。
func (s *Service) DeleteSite(ctx context.Context, filename string) error {
	return s.lister.DeleteSite(ctx, filename)
}

type dualLister struct {
	realLister       Lister
	fixtureLister    Lister
	localUnavailable bool
	forceFixture     bool
}

func (d *dualLister) ListSites(ctx context.Context) ([]Site, error) {
	if d.forceFixture {
		return d.fixtureLister.ListSites(ctx)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.ListSites(ctx)
	}
	if d.localUnavailable {
		return d.fixtureLister.ListSites(ctx)
	}
	return d.realLister.ListSites(ctx)
}

func (d *dualLister) GetSiteConfig(ctx context.Context, filename string) (string, error) {
	if d.forceFixture {
		return d.fixtureLister.GetSiteConfig(ctx, filename)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.GetSiteConfig(ctx, filename)
	}
	if d.localUnavailable {
		return d.fixtureLister.GetSiteConfig(ctx, filename)
	}
	return d.realLister.GetSiteConfig(ctx, filename)
}

func (d *dualLister) UpdateSiteConfig(ctx context.Context, filename string, content string) error {
	if d.forceFixture {
		return d.fixtureLister.UpdateSiteConfig(ctx, filename, content)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.UpdateSiteConfig(ctx, filename, content)
	}
	if d.localUnavailable {
		return d.fixtureLister.UpdateSiteConfig(ctx, filename, content)
	}
	return d.realLister.UpdateSiteConfig(ctx, filename, content)
}

func (d *dualLister) DeleteSite(ctx context.Context, filename string) error {
	if d.forceFixture {
		return d.fixtureLister.DeleteSite(ctx, filename)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.DeleteSite(ctx, filename)
	}
	if d.localUnavailable {
		return d.fixtureLister.DeleteSite(ctx, filename)
	}
	return d.realLister.DeleteSite(ctx, filename)
}

// DetectLister 依据系统环境变量与目录存在情况自动选择并初始化最佳的 Lister。
func DetectLister(logger *slog.Logger) Lister {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("SERVERLITE_NGINX_MODE")))
	fixture := NewFixtureLister()
	if mode == "fixture" {
		logger.Info("nginx service: using fixture lister as forced by SERVERLITE_NGINX_MODE")
		return &dualLister{fixtureLister: fixture, forceFixture: true}
	}

	availableDir := "/etc/nginx/sites-available"
	enabledDir := "/etc/nginx/sites-enabled"

	if envAvail := os.Getenv("SERVERLITE_NGINX_AVAILABLE_DIR"); envAvail != "" {
		availableDir = envAvail
	}
	if envEnabled := os.Getenv("SERVERLITE_NGINX_ENABLED_DIR"); envEnabled != "" {
		enabledDir = envEnabled
	}

	realLister := NewParserLister(availableDir, enabledDir)

	// 探测 availableDir 配置目录是否存在
	info, err := os.Stat(availableDir)
	if err != nil || !info.IsDir() {
		// 尝试回退探测 /etc/nginx/conf.d
		confDPath := "/etc/nginx/conf.d"
		if fallbackInfo, fallbackErr := os.Stat(confDPath); fallbackErr == nil && fallbackInfo.IsDir() {
			logger.Info("nginx service: sites-available not found, falling back to conf.d", "path", confDPath)
			realConfDLister := NewParserLister(confDPath, confDPath)
			return &dualLister{realLister: realConfDLister, fixtureLister: fixture, localUnavailable: false}
		}

		logger.Warn("local nginx config directory unavailable, dual-mode will fall back to fixture for local session", "path", availableDir)
		return &dualLister{realLister: realLister, fixtureLister: fixture, localUnavailable: true}
	}

	logger.Info("nginx service: directories scanned successfully", "available", availableDir, "enabled", enabledDir)
	return &dualLister{realLister: realLister, fixtureLister: fixture, localUnavailable: false}
}
