package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"serverlite/internal/audit"
	"serverlite/internal/service/docker"
)

// DockerHandler 提供 Docker 容器的视图与控制接口。
type DockerHandler struct {
	service  *docker.Service
	auditSvc *audit.Service
	logger   *slog.Logger
}

// NewDockerHandler 创建 Docker API 处理程序。
func NewDockerHandler(service *docker.Service, auditSvc *audit.Service, logger *slog.Logger) *DockerHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &DockerHandler{
		service:  service,
		auditSvc: auditSvc,
		logger:   logger,
	}
}

type containerSummary struct {
	ID        string        `json:"id"`
	Names     []string      `json:"names"`
	Image     string        `json:"image"`
	State     string        `json:"state"`
	Status    string        `json:"status"`
	Ports     []docker.Port `json:"ports"`
	IPAddress string        `json:"ip_address"`
	Created   int64         `json:"created"`
}

type containerDetail struct {
	containerSummary
	Command      string         `json:"command"`
	StartedAt    string         `json:"started_at"`
	FinishedAt   string         `json:"finished_at"`
	RestartCount int            `json:"restart_count"`
	OOMKilled    bool           `json:"oom_killed"`
	Mounts       []docker.Mount `json:"mounts"`
	Env          []string       `json:"env,omitempty"`
}

type logsResponse struct {
	Logs string `json:"logs"`
}

// List 处理 GET /docker/containers。
func (h *DockerHandler) List(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", "Docker 服务未启用", nil)
		return
	}

	containers, err := h.service.ListContainers(r.Context())
	if err != nil {
		if errors.Is(err, docker.ErrDockerPermissionDenied) {
			WriteError(w, r, http.StatusForbidden, "DOCKER_PERMISSION_DENIED", "当前 SSH 用户无 docker 套接字访问权限，请将其加入 docker 组或改用 root 登录", nil)
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "LIST_CONTAINERS_FAILED", "读取 Docker 容器列表失败", nil)
		return
	}

	response := make([]containerSummary, 0, len(containers))
	for _, c := range containers {
		response = append(response, toContainerSummary(c))
	}
	WriteData(w, r, http.StatusOK, response)
}

// Get 处理 GET /docker/containers/{id}。
func (h *DockerHandler) Get(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", "Docker 服务未启用", nil)
		return
	}

	id := chi.URLParam(r, "id")
	detail, err := h.service.GetContainer(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, docker.ErrContainerNotFound):
			WriteError(w, r, http.StatusNotFound, "CONTAINER_NOT_FOUND", "容器不存在", nil)
		case errors.Is(err, docker.ErrInvalidContainerID):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "容器 ID 不合法", map[string]string{"field": "id"})
		case errors.Is(err, docker.ErrDockerPermissionDenied):
			WriteError(w, r, http.StatusForbidden, "DOCKER_PERMISSION_DENIED", "当前 SSH 用户无 docker 套接字访问权限", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "SHOW_CONTAINER_FAILED", "读取容器详情失败", nil)
		}
		return
	}

	WriteData(w, r, http.StatusOK, toContainerDetail(detail))
}

// Logs 处理 GET /docker/containers/{id}/logs。
func (h *DockerHandler) Logs(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", "Docker 服务未启用", nil)
		return
	}

	id := chi.URLParam(r, "id")
	limitStr := r.URL.Query().Get("limit")
	limit := 100 // 默认返回 100 行日志
	if limitStr != "" {
		if val, err := strconv.Atoi(limitStr); err == nil && val > 0 {
			limit = val
		}
	}

	logs, err := h.service.GetContainerLogs(r.Context(), id, limit)
	if err != nil {
		switch {
		case errors.Is(err, docker.ErrContainerNotFound):
			WriteError(w, r, http.StatusNotFound, "CONTAINER_NOT_FOUND", "容器不存在", nil)
		case errors.Is(err, docker.ErrInvalidContainerID):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "容器 ID 不合法", map[string]string{"field": "id"})
		case errors.Is(err, docker.ErrDockerPermissionDenied):
			WriteError(w, r, http.StatusForbidden, "DOCKER_PERMISSION_DENIED", "当前 SSH 用户无 docker 套接字访问权限", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "GET_CONTAINER_LOGS_FAILED", "获取容器日志失败", nil)
		}
		return
	}

	WriteData(w, r, http.StatusOK, logsResponse{Logs: logs})
}

func toContainerSummary(c docker.Container) containerSummary {
	return containerSummary{
		ID:        c.ID,
		Names:     c.Names,
		Image:     c.Image,
		State:     c.State,
		Status:    c.Status,
		Ports:     c.Ports,
		IPAddress: c.IPAddress,
		Created:   c.Created,
	}
}

func toContainerDetail(d docker.ContainerDetail) containerDetail {
	return containerDetail{
		containerSummary: toContainerSummary(d.Container),
		Command:          d.Command,
		StartedAt:        d.StartedAt,
		FinishedAt:       d.FinishedAt,
		RestartCount:     d.RestartCount,
		OOMKilled:        d.OOMKilled,
		Mounts:           d.Mounts,
		Env:              d.Env,
	}
}

// Start 处理 POST /docker/containers/{id}/start。
func (h *DockerHandler) Start(w http.ResponseWriter, r *http.Request) {
	h.control(w, r, "start", audit.ActionContainerStart)
}

// Stop 处理 POST /docker/containers/{id}/stop。
func (h *DockerHandler) Stop(w http.ResponseWriter, r *http.Request) {
	h.control(w, r, "stop", audit.ActionContainerStop)
}

// Restart 处理 POST /docker/containers/{id}/restart。
func (h *DockerHandler) Restart(w http.ResponseWriter, r *http.Request) {
	h.control(w, r, "restart", audit.ActionContainerRestart)
}

func (h *DockerHandler) control(w http.ResponseWriter, r *http.Request, action string, auditAction audit.Action) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", "Docker 服务未启用", nil)
		return
	}
	id := chi.URLParam(r, "id")

	var err error
	switch action {
	case "start":
		err = h.service.StartContainer(r.Context(), id)
	case "stop":
		err = h.service.StopContainer(r.Context(), id)
	case "restart":
		err = h.service.RestartContainer(r.Context(), id)
	}

	if err != nil {
		recordMutateAudit(r, h.auditSvc, h.logger, auditAction, "container", id, audit.ResultFailure, map[string]any{"error": err.Error()})
		switch {
		case errors.Is(err, docker.ErrContainerNotFound):
			WriteError(w, r, http.StatusNotFound, "CONTAINER_NOT_FOUND", "容器不存在", nil)
		case errors.Is(err, docker.ErrInvalidContainerID):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "容器 ID 不合法", map[string]string{"field": "id"})
		case errors.Is(err, docker.ErrDockerPermissionDenied):
			WriteError(w, r, http.StatusForbidden, "DOCKER_PERMISSION_DENIED", "当前 SSH 用户无 docker 套接字访问权限", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "CONTROL_CONTAINER_FAILED", "控制容器失败", nil)
		}
		return
	}

	recordMutateAudit(r, h.auditSvc, h.logger, auditAction, "container", id, audit.ResultSuccess, nil)
	WriteData(w, r, http.StatusOK, map[string]bool{"success": true})
}

// Delete 处理 DELETE /docker/containers/{id}?confirm={id}。
func (h *DockerHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", "Docker 服务未启用", nil)
		return
	}
	id := chi.URLParam(r, "id")

	if err := RequireConfirm(r, id); err != nil {
		WriteConfirmRequired(w, r, id)
		return
	}

	err := h.service.DeleteContainer(r.Context(), id)
	if err != nil {
		recordMutateAudit(r, h.auditSvc, h.logger, audit.ActionContainerDelete, "container", id, audit.ResultFailure, map[string]any{"error": err.Error()})
		switch {
		case errors.Is(err, docker.ErrContainerNotFound):
			WriteError(w, r, http.StatusNotFound, "CONTAINER_NOT_FOUND", "容器不存在", nil)
		case errors.Is(err, docker.ErrInvalidContainerID):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "容器 ID 不合法", map[string]string{"field": "id"})
		case errors.Is(err, docker.ErrDockerPermissionDenied):
			WriteError(w, r, http.StatusForbidden, "DOCKER_PERMISSION_DENIED", "当前 SSH 用户无 docker 套接字访问权限", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "DELETE_CONTAINER_FAILED", "删除容器失败", nil)
		}
		return
	}

	recordMutateAudit(r, h.auditSvc, h.logger, audit.ActionContainerDelete, "container", id, audit.ResultSuccess, nil)
	w.WriteHeader(http.StatusNoContent)
}
