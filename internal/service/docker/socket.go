package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"serverlite/internal/sshctx"
)

// ErrDockerPermissionDenied 表示远端 SSH 用户没有访问 docker socket 的权限。
var ErrDockerPermissionDenied = errors.New("docker socket permission denied")

// SocketLister 实现通过 Unix Domain Socket 访问 Docker 引擎的 Lister 接口。
//
// Dual Mode：每次请求都从 ctx 取出 *ssh.Client；存在则通过 SSH 隧道连接远端 docker.sock，
// 否则连接本地 docker.sock。同一 SocketLister 可同时服务多个会话。
type SocketLister struct {
	socketPath string
	timeout    time.Duration
}

// NewSocketLister 创建一个指向指定 Unix Socket 路径的 SocketLister。
func NewSocketLister(socketPath string) *SocketLister {
	return &SocketLister{
		socketPath: socketPath,
		timeout:    10 * time.Second,
	}
}

// httpClient 根据 ctx 中是否存在 *ssh.Client 返回对应的 HTTP 客户端。
func (s *SocketLister) httpClient(ctx context.Context) *http.Client {
	transport := &http.Transport{
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			if client, ok := sshctx.ClientFromContext(ctx); ok {
				// 远程模式：通过 SSH 隧道拨号到远端 docker.sock。
				return client.Dial("unix", s.socketPath)
			}
			var dialer net.Dialer
			return dialer.DialContext(dctx, "unix", s.socketPath)
		},
		DisableKeepAlives: true,
	}
	return &http.Client{Transport: transport, Timeout: s.timeout}
}

type dockerPortAPI struct {
	IP          string `json:"IP"`
	PrivatePort uint16 `json:"PrivatePort"`
	PublicPort  uint16 `json:"PublicPort"`
	Type        string `json:"Type"`
}

type dockerContainerAPI struct {
	ID              string          `json:"Id"`
	Names           []string        `json:"Names"`
	Image           string          `json:"Image"`
	State           string          `json:"State"`
	Status          string          `json:"Status"`
	Created         int64           `json:"Created"`
	Ports           []dockerPortAPI `json:"Ports"`
	NetworkSettings struct {
		Networks map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// ListContainers 从 Docker unix socket 拉取所有容器列表。
func (s *SocketLister) ListContainers(ctx context.Context) ([]Container, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/v1.40/containers/json?all=1", nil)
	if err != nil {
		return nil, fmt.Errorf("create docker list request: %w", err)
	}

	resp, err := s.httpClient(ctx).Do(req)
	if err != nil {
		return nil, classifyDialError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrDockerPermissionDenied
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("docker list returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var rawContainers []dockerContainerAPI
	if err := json.NewDecoder(resp.Body).Decode(&rawContainers); err != nil {
		return nil, fmt.Errorf("decode docker containers list: %w", err)
	}

	containers := make([]Container, 0, len(rawContainers))
	for _, raw := range rawContainers {
		names := make([]string, len(raw.Names))
		for i, name := range raw.Names {
			names[i] = strings.TrimPrefix(name, "/")
		}
		ports := make([]Port, len(raw.Ports))
		for i, p := range raw.Ports {
			ports[i] = Port{
				IP:          p.IP,
				PrivatePort: p.PrivatePort,
				PublicPort:  p.PublicPort,
				Type:        p.Type,
			}
		}
		ip := ""
		for _, netSettings := range raw.NetworkSettings.Networks {
			if netSettings.IPAddress != "" {
				ip = netSettings.IPAddress
				break
			}
		}
		containers = append(containers, Container{
			ID:        raw.ID,
			Names:     names,
			Image:     raw.Image,
			State:     raw.State,
			Status:    raw.Status,
			Ports:     ports,
			IPAddress: ip,
			Created:   raw.Created,
		})
	}

	return containers, nil
}

type dockerDetailAPI struct {
	ID      string   `json:"Id"`
	Name    string   `json:"Name"`
	Created string   `json:"Created"`
	Path    string   `json:"Path"`
	Args    []string `json:"Args"`
	State   struct {
		Status       string `json:"Status"`
		Running      bool   `json:"Running"`
		OOMKilled    bool   `json:"OOMKilled"`
		RestartCount int    `json:"RestartCount"`
		StartedAt    string `json:"StartedAt"`
		FinishedAt   string `json:"FinishedAt"`
	} `json:"State"`
	Config struct {
		Image string   `json:"Image"`
		Cmd   []string `json:"Cmd"`
		Env   []string `json:"Env"`
	} `json:"Config"`
	Mounts []struct {
		Source      string `json:"Source"`
		Destination string `json:"Destination"`
		Mode        string `json:"Mode"`
	} `json:"Mounts"`
	NetworkSettings struct {
		IPAddress string `json:"IPAddress"`
		Networks  map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// GetContainer 从 Docker unix socket 拉取指定容器的详细数据。
func (s *SocketLister) GetContainer(ctx context.Context, id string) (ContainerDetail, error) {
	if id == "" {
		return ContainerDetail{}, ErrInvalidContainerID
	}

	url := fmt.Sprintf("http://localhost/v1.40/containers/%s/json", id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ContainerDetail{}, fmt.Errorf("create docker inspect request: %w", err)
	}

	resp, err := s.httpClient(ctx).Do(req)
	if err != nil {
		return ContainerDetail{}, classifyDialError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ContainerDetail{}, ErrContainerNotFound
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return ContainerDetail{}, ErrDockerPermissionDenied
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return ContainerDetail{}, fmt.Errorf("docker inspect returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var raw dockerDetailAPI
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return ContainerDetail{}, fmt.Errorf("decode docker inspect response: %w", err)
	}

	cmdStr := raw.Path
	if len(raw.Args) > 0 {
		cmdStr = fmt.Sprintf("%s %s", raw.Path, strings.Join(raw.Args, " "))
	} else if len(raw.Config.Cmd) > 0 {
		cmdStr = strings.Join(raw.Config.Cmd, " ")
	}

	mounts := make([]Mount, len(raw.Mounts))
	for i, m := range raw.Mounts {
		mounts[i] = Mount{
			Source:      m.Source,
			Destination: m.Destination,
			Mode:        m.Mode,
		}
	}

	ip := raw.NetworkSettings.IPAddress
	if ip == "" {
		for _, netSettings := range raw.NetworkSettings.Networks {
			if netSettings.IPAddress != "" {
				ip = netSettings.IPAddress
				break
			}
		}
	}

	var createdUnix int64
	if t, err := time.Parse(time.RFC3339Nano, raw.Created); err == nil {
		createdUnix = t.Unix()
	}

	return ContainerDetail{
		Container: Container{
			ID:        raw.ID,
			Names:     []string{strings.TrimPrefix(raw.Name, "/")},
			Image:     raw.Config.Image,
			State:     raw.State.Status,
			Status:    raw.State.Status,
			IPAddress: ip,
			Created:   createdUnix,
			Ports:     nil,
		},
		Command:      cmdStr,
		StartedAt:    raw.State.StartedAt,
		FinishedAt:   raw.State.FinishedAt,
		RestartCount: raw.State.RestartCount,
		OOMKilled:    raw.State.OOMKilled,
		Mounts:       mounts,
		Env:          raw.Config.Env,
	}, nil
}

// GetContainerLogs 从 Docker socket 获取日志流，并对 Multiplexed 流做分离解析。
func (s *SocketLister) GetContainerLogs(ctx context.Context, id string, limit int) (string, error) {
	if id == "" {
		return "", ErrInvalidContainerID
	}

	tailParam := "all"
	if limit > 0 {
		tailParam = fmt.Sprintf("%d", limit)
	}

	url := fmt.Sprintf("http://localhost/v1.40/containers/%s/logs?stdout=1&stderr=1&tail=%s&timestamps=0", id, tailParam)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("create docker logs request: %w", err)
	}

	resp, err := s.httpClient(ctx).Do(req)
	if err != nil {
		return "", classifyDialError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", ErrContainerNotFound
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return "", ErrDockerPermissionDenied
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("docker logs returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	rawLogs, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read docker logs response: %w", err)
	}

	return parseDockerLogs(rawLogs), nil
}

// classifyDialError 把 "permission denied" 风格的拨号错误映射为 ErrDockerPermissionDenied，
// 便于 API 层返回 403 + 友好提示。
func classifyDialError(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "permission denied") {
		return ErrDockerPermissionDenied
	}
	return err
}

// parseDockerLogs 负责兼容处理 Docker TTY 开启（纯文本）和未开启（8字节 Multiplex 帧头）的日志流。
func parseDockerLogs(raw []byte) string {
	var builder strings.Builder
	idx := 0
	n := len(raw)
	isMultiplexed := true

	for idx < n {
		if idx+8 > n {
			isMultiplexed = false
			break
		}
		streamType := raw[idx]
		if streamType != 1 && streamType != 2 && streamType != 0 {
			isMultiplexed = false
			break
		}
		if raw[idx+1] != 0 || raw[idx+2] != 0 || raw[idx+3] != 0 {
			isMultiplexed = false
			break
		}
		size := uint32(raw[idx+4])<<24 | uint32(raw[idx+5])<<16 | uint32(raw[idx+6])<<8 | uint32(raw[idx+7])
		if idx+8+int(size) > n {
			isMultiplexed = false
			break
		}
		idx += 8 + int(size)
	}

	if !isMultiplexed {
		return string(raw)
	}

	idx = 0
	for idx+8 <= n {
		size := uint32(raw[idx+4])<<24 | uint32(raw[idx+5])<<16 | uint32(raw[idx+6])<<8 | uint32(raw[idx+7])
		idx += 8
		if idx+int(size) <= n {
			builder.Write(raw[idx : idx+int(size)])
			idx += int(size)
		} else {
			builder.Write(raw[idx:])
			break
		}
	}
	return builder.String()
}

func validateContainerID(id string) error {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 128 {
		return ErrInvalidContainerID
	}
	for _, char := range id {
		switch {
		case char >= 'a' && char <= 'z':
		case char >= 'A' && char <= 'Z':
		case char >= '0' && char <= '9':
		case char == '-' || char == '_':
		default:
			return ErrInvalidContainerID
		}
	}
	return nil
}

func (s *SocketLister) postAction(ctx context.Context, id string, action string) error {
	if err := validateContainerID(id); err != nil {
		return err
	}
	url := fmt.Sprintf("http://localhost/v1.40/containers/%s/%s", id, action)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return fmt.Errorf("create docker %s request: %w", action, err)
	}
	resp, err := s.httpClient(ctx).Do(req)
	if err != nil {
		return classifyDialError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrContainerNotFound
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return ErrDockerPermissionDenied
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("docker %s returned HTTP %d: %s", action, resp.StatusCode, string(body))
	}
	return nil
}

// StartContainer 启动指定的 Docker 容器。
func (s *SocketLister) StartContainer(ctx context.Context, id string) error {
	return s.postAction(ctx, id, "start")
}

// StopContainer 停止指定的 Docker 容器。
func (s *SocketLister) StopContainer(ctx context.Context, id string) error {
	return s.postAction(ctx, id, "stop")
}

// RestartContainer 重启指定的 Docker 容器。
func (s *SocketLister) RestartContainer(ctx context.Context, id string) error {
	return s.postAction(ctx, id, "restart")
}

// DeleteContainer 删除指定的 Docker 容器。
func (s *SocketLister) DeleteContainer(ctx context.Context, id string) error {
	if err := validateContainerID(id); err != nil {
		return err
	}
	url := fmt.Sprintf("http://localhost/v1.40/containers/%s?v=1", id)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return fmt.Errorf("create docker delete request: %w", err)
	}
	resp, err := s.httpClient(ctx).Do(req)
	if err != nil {
		return classifyDialError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrContainerNotFound
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return ErrDockerPermissionDenied
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("docker delete returned HTTP %d: %s", resp.StatusCode, string(body))
	}
	return nil
}
