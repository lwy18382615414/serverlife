package docker

import (
	"context"
	"errors"
)

var (
	// ErrContainerNotFound 表示指定的容器不存在。
	ErrContainerNotFound = errors.New("container not found")
	// ErrInvalidContainerID 表示传入的容器 ID 不合法。
	ErrInvalidContainerID = errors.New("invalid container id")
)

// Port 描述容器的端口映射关系。
type Port struct {
	IP          string `json:"ip"`
	PrivatePort uint16 `json:"private_port"`
	PublicPort  uint16 `json:"public_port"`
	Type        string `json:"type"`
}

// Container 描述 Docker 容器的概要信息。
type Container struct {
	ID        string `json:"id"`
	Names     []string `json:"names"`
	Image     string `json:"image"`
	State     string `json:"state"`
	Status    string `json:"status"`
	Ports     []Port `json:"ports"`
	IPAddress string `json:"ip_address"`
	Created   int64  `json:"created"`
}

// Mount 描述容器的卷挂载关系。
type Mount struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Mode        string `json:"mode"`
}

// ContainerDetail 描述 Docker 容器的详细配置与运行状态。
type ContainerDetail struct {
	Container
	Command      string   `json:"command"`
	StartedAt    string   `json:"started_at"`
	FinishedAt   string   `json:"finished_at"`
	RestartCount int      `json:"restart_count"`
	OOMKilled    bool     `json:"oom_killed"`
	Mounts       []Mount  `json:"mounts"`
	Env          []string `json:"env,omitempty"`
}

// Lister 定义读取与控制 Docker 容器的接口。
type Lister interface {
	// ListContainers 列出所有容器，包括运行中与已停止的。
	ListContainers(ctx context.Context) ([]Container, error)
	// GetContainer 返回指定容器的详细状态信息。
	GetContainer(ctx context.Context, id string) (ContainerDetail, error)
	// GetContainerLogs 返回指定容器的日志内容。
	GetContainerLogs(ctx context.Context, id string, limit int) (string, error)

	// 控制与删除操作
	StartContainer(ctx context.Context, id string) error
	StopContainer(ctx context.Context, id string) error
	RestartContainer(ctx context.Context, id string) error
	DeleteContainer(ctx context.Context, id string) error
}
