package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"serverlite/internal/audit"
	"serverlite/internal/auth"
)

// HostsHandler 管理主机簿：只保存非敏感字段，凭证由用户登录时即时输入。
type HostsHandler struct {
	store    auth.HostStore
	auditSvc *audit.Service
	logger   *slog.Logger
}

// NewHostsHandler 创建主机簿 handler。
func NewHostsHandler(store auth.HostStore, auditSvc *audit.Service, logger *slog.Logger) *HostsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &HostsHandler{store: store, auditSvc: auditSvc, logger: logger}
}

type hostView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Remark   string `json:"remark,omitempty"`
}

type createHostRequest struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Remark   string `json:"remark"`
}

type updateHostRequest struct {
	Name   *string `json:"name"`
	Remark *string `json:"remark"`
}

// List 处理 GET /hosts。
func (h *HostsHandler) List(w http.ResponseWriter, r *http.Request) {
	hosts, err := h.store.ListHosts(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "LIST_HOSTS_FAILED", "读取主机簿失败", nil)
		return
	}
	response := make([]hostView, 0, len(hosts))
	for _, host := range hosts {
		response = append(response, toHostView(host))
	}
	WriteData(w, r, http.StatusOK, response)
}

// Create 处理 POST /hosts。
func (h *HostsHandler) Create(w http.ResponseWriter, r *http.Request) {
	var request createHostRequest
	if err := decodeJSON(w, r, &request); err != nil {
		WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", "请求 JSON 不合法", nil)
		return
	}
	host, err := h.store.CreateHost(r.Context(), auth.CreateHostInput{
		Name:     request.Name,
		Host:     request.Host,
		Port:     request.Port,
		Username: request.Username,
		Remark:   request.Remark,
	})
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidHostInput):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "主机字段不合法", nil)
		case errors.Is(err, auth.ErrHostAlreadyExists):
			WriteError(w, r, http.StatusConflict, "HOST_ALREADY_EXISTS", "同名主机已存在", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "CREATE_HOST_FAILED", "新增主机失败", nil)
		}
		return
	}
	remoteAddr, userAgent := requestAudit(r)
	recordAuditEvent(r.Context(), h.auditSvc, h.logger, audit.AppendInput{
		Action:     audit.ActionHostCreate,
		Result:     audit.ResultSuccess,
		TargetType: "host",
		TargetID:   host.ID,
		Metadata:   map[string]any{"host": host.Host, "port": host.Port, "username": host.Username},
		RemoteAddr: remoteAddr,
		UserAgent:  userAgent,
	})
	w.Header().Set("Location", "/api/v1/hosts/"+host.ID)
	WriteData(w, r, http.StatusCreated, toHostView(host))
}

// Update 处理 PATCH /hosts/{id}。
func (h *HostsHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var request updateHostRequest
	if err := decodeJSON(w, r, &request); err != nil {
		WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", "请求 JSON 不合法", nil)
		return
	}
	if request.Name == nil && request.Remark == nil {
		WriteError(w, r, http.StatusUnprocessableEntity, "NO_HOST_UPDATE", "没有可更新的字段", nil)
		return
	}
	host, err := h.store.UpdateHost(r.Context(), id, auth.UpdateHostInput{Name: request.Name, Remark: request.Remark})
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidHostInput):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "主机字段不合法", nil)
		case errors.Is(err, auth.ErrHostNotFound):
			WriteError(w, r, http.StatusNotFound, "HOST_NOT_FOUND", "主机不存在", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "UPDATE_HOST_FAILED", "更新主机失败", nil)
		}
		return
	}
	remoteAddr, userAgent := requestAudit(r)
	recordAuditEvent(r.Context(), h.auditSvc, h.logger, audit.AppendInput{
		Action:     audit.ActionHostUpdate,
		Result:     audit.ResultSuccess,
		TargetType: "host",
		TargetID:   host.ID,
		RemoteAddr: remoteAddr,
		UserAgent:  userAgent,
	})
	WriteData(w, r, http.StatusOK, toHostView(host))
}

// Delete 处理 DELETE /hosts/{id}?confirm={id}。
func (h *HostsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := RequireConfirm(r, id); err != nil {
		WriteConfirmRequired(w, r, id)
		return
	}
	if err := h.store.DeleteHost(r.Context(), id); err != nil {
		switch {
		case errors.Is(err, auth.ErrHostNotFound):
			WriteError(w, r, http.StatusNotFound, "HOST_NOT_FOUND", "主机不存在", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "DELETE_HOST_FAILED", "删除主机失败", nil)
		}
		return
	}
	remoteAddr, userAgent := requestAudit(r)
	recordAuditEvent(r.Context(), h.auditSvc, h.logger, audit.AppendInput{
		Action:     audit.ActionHostDelete,
		Result:     audit.ResultSuccess,
		TargetType: "host",
		TargetID:   id,
		RemoteAddr: remoteAddr,
		UserAgent:  userAgent,
	})
	w.WriteHeader(http.StatusNoContent)
}

func toHostView(host auth.Host) hostView {
	return hostView{
		ID:       host.ID,
		Name:     host.Name,
		Host:     host.Host,
		Port:     host.Port,
		Username: host.Username,
		Remark:   host.Remark,
	}
}
