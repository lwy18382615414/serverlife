package docker

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"serverlite/internal/sshctx"
)

// Service 封装 Docker 容器管理的业务层操作。
type Service struct {
	lister Lister
}

// NewService 创建 Docker 业务服务实例。
func NewService(lister Lister) *Service {
	return &Service{lister: lister}
}

// ListContainers 获取容器概要列表。
func (s *Service) ListContainers(ctx context.Context) ([]Container, error) {
	return s.lister.ListContainers(ctx)
}

// GetContainer 获取指定容器的详情。
func (s *Service) GetContainer(ctx context.Context, id string) (ContainerDetail, error) {
	return s.lister.GetContainer(ctx, id)
}

// GetContainerLogs 获取指定容器的最新日志。
func (s *Service) GetContainerLogs(ctx context.Context, id string, limit int) (string, error) {
	return s.lister.GetContainerLogs(ctx, id, limit)
}

// StartContainer 启动容器。
func (s *Service) StartContainer(ctx context.Context, id string) error {
	return s.lister.StartContainer(ctx, id)
}

// StopContainer 停止容器。
func (s *Service) StopContainer(ctx context.Context, id string) error {
	return s.lister.StopContainer(ctx, id)
}

// RestartContainer 重启容器。
func (s *Service) RestartContainer(ctx context.Context, id string) error {
	return s.lister.RestartContainer(ctx, id)
}

// DeleteContainer 删除容器。
func (s *Service) DeleteContainer(ctx context.Context, id string) error {
	return s.lister.DeleteContainer(ctx, id)
}

type dualLister struct {
	realLister       Lister
	fixtureLister    Lister
	localUnavailable bool
	forceFixture     bool
}

func (d *dualLister) ListContainers(ctx context.Context) ([]Container, error) {
	if d.forceFixture {
		return d.fixtureLister.ListContainers(ctx)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.ListContainers(ctx)
	}
	if d.localUnavailable {
		return d.fixtureLister.ListContainers(ctx)
	}
	return d.realLister.ListContainers(ctx)
}

func (d *dualLister) GetContainer(ctx context.Context, id string) (ContainerDetail, error) {
	if d.forceFixture {
		return d.fixtureLister.GetContainer(ctx, id)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.GetContainer(ctx, id)
	}
	if d.localUnavailable {
		return d.fixtureLister.GetContainer(ctx, id)
	}
	return d.realLister.GetContainer(ctx, id)
}

func (d *dualLister) GetContainerLogs(ctx context.Context, id string, limit int) (string, error) {
	if d.forceFixture {
		return d.fixtureLister.GetContainerLogs(ctx, id, limit)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.GetContainerLogs(ctx, id, limit)
	}
	if d.localUnavailable {
		return d.fixtureLister.GetContainerLogs(ctx, id, limit)
	}
	return d.realLister.GetContainerLogs(ctx, id, limit)
}

func (d *dualLister) StartContainer(ctx context.Context, id string) error {
	if d.forceFixture {
		return d.fixtureLister.StartContainer(ctx, id)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.StartContainer(ctx, id)
	}
	if d.localUnavailable {
		return d.fixtureLister.StartContainer(ctx, id)
	}
	return d.realLister.StartContainer(ctx, id)
}

func (d *dualLister) StopContainer(ctx context.Context, id string) error {
	if d.forceFixture {
		return d.fixtureLister.StopContainer(ctx, id)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.StopContainer(ctx, id)
	}
	if d.localUnavailable {
		return d.fixtureLister.StopContainer(ctx, id)
	}
	return d.realLister.StopContainer(ctx, id)
}

func (d *dualLister) RestartContainer(ctx context.Context, id string) error {
	if d.forceFixture {
		return d.fixtureLister.RestartContainer(ctx, id)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.RestartContainer(ctx, id)
	}
	if d.localUnavailable {
		return d.fixtureLister.RestartContainer(ctx, id)
	}
	return d.realLister.RestartContainer(ctx, id)
}

func (d *dualLister) DeleteContainer(ctx context.Context, id string) error {
	if d.forceFixture {
		return d.fixtureLister.DeleteContainer(ctx, id)
	}
	if _, ok := sshctx.ClientFromContext(ctx); ok {
		return d.realLister.DeleteContainer(ctx, id)
	}
	if d.localUnavailable {
		return d.fixtureLister.DeleteContainer(ctx, id)
	}
	return d.realLister.DeleteContainer(ctx, id)
}

// DetectLister 依据系统环境变量或真实 Unix Socket 探测情况返回最佳的 Lister。
// 通过将 SERVERLITE_DOCKER_MODE 设为 fixture 可以强制强制回退。
func DetectLister(logger *slog.Logger) Lister {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("SERVERLITE_DOCKER_MODE")))
	fixture := NewFixtureLister()
	if mode == "fixture" {
		logger.Info("docker service: using fixture lister as forced by SERVERLITE_DOCKER_MODE")
		return &dualLister{fixtureLister: fixture, forceFixture: true}
	}

	socketPath := "/var/run/docker.sock"
	if envPath := os.Getenv("SERVERLITE_DOCKER_SOCKET"); envPath != "" {
		socketPath = envPath
	}

	realLister := NewSocketLister(socketPath)

	// 探测 socket 是否存在且可读写
	info, err := os.Stat(socketPath)
	if err != nil {
		logger.Warn("local docker socket unavailable, dual-mode will fall back to fixture for local session", "path", socketPath, "error", err)
		return &dualLister{realLister: realLister, fixtureLister: fixture, localUnavailable: true}
	}

	// 进一步判断是否是 Socket 文件（在某些 Windows 环境下 os.ModeSocket 判定可能不支持，只判断不为 Dir 即可）
	if info.IsDir() {
		logger.Warn("local docker socket path is a directory, dual-mode will fall back to fixture for local session", "path", socketPath)
		return &dualLister{realLister: realLister, fixtureLister: fixture, localUnavailable: true}
	}

	logger.Info("docker service: socket connection established", "path", socketPath)
	return &dualLister{realLister: realLister, fixtureLister: fixture, localUnavailable: false}
}
