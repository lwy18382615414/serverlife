package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"serverlite/internal/audit"
	"serverlite/internal/service/systemd"
)

// ServicesHandler 提供 systemd service 单元的视图与控制操作。
type ServicesHandler struct {
	service  *systemd.Service
	auditSvc *audit.Service
	logger   *slog.Logger
}

// NewServicesHandler 创建 services handler。
func NewServicesHandler(service *systemd.Service, auditSvc *audit.Service, logger *slog.Logger) *ServicesHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ServicesHandler{
		service:  service,
		auditSvc: auditSvc,
		logger:   logger,
	}
}

type serviceSummary struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	LoadState   string `json:"load_state"`
	ActiveState string `json:"active_state"`
	SubState    string `json:"sub_state"`
}

type serviceDetail struct {
	serviceSummary
	UnitFileState string    `json:"unit_file_state,omitempty"`
	FragmentPath  string    `json:"fragment_path,omitempty"`
	MainPID       int       `json:"main_pid,omitempty"`
	StartedAt     time.Time `json:"started_at,omitempty"`
	DocURLs       []string  `json:"doc_urls,omitempty"`
	Triggers      []string  `json:"triggers,omitempty"`
}

// List 处理 GET /services，可按 state 过滤。
func (h *ServicesHandler) List(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "SERVICES_UNAVAILABLE", "systemd 服务接入未启用", nil)
		return
	}
	state := systemd.StateFilter(strings.TrimSpace(r.URL.Query().Get("state")))
	if state == "all" {
		state = systemd.StateFilterAll
	}
	if !systemd.ValidStateFilter(state) {
		WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "state 仅允许 all/running/failed/inactive", map[string]string{"field": "state"})
		return
	}
	units, err := h.service.ListUnits(r.Context(), state)
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "LIST_SERVICES_FAILED", "读取 systemd 服务失败", nil)
		return
	}
	response := make([]serviceSummary, 0, len(units))
	for _, unit := range units {
		response = append(response, toServiceSummary(unit))
	}
	WriteData(w, r, http.StatusOK, response)
}

// Get 处理 GET /services/{name}，返回单元详情。
func (h *ServicesHandler) Get(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "SERVICES_UNAVAILABLE", "systemd 服务接入未启用", nil)
		return
	}
	name := chi.URLParam(r, "name")
	detail, err := h.service.ShowUnit(r.Context(), name)
	if err != nil {
		switch {
		case errors.Is(err, systemd.ErrInvalidUnitName):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "单元名称不合法", map[string]string{"field": "name"})
		case errors.Is(err, systemd.ErrUnitNotFound):
			WriteError(w, r, http.StatusNotFound, "SERVICE_NOT_FOUND", "service 单元不存在", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "SHOW_SERVICE_FAILED", "读取 service 详情失败", nil)
		}
		return
	}
	WriteData(w, r, http.StatusOK, toServiceDetail(detail))
}

func toServiceSummary(unit systemd.Unit) serviceSummary {
	return serviceSummary{
		Name:        unit.Name,
		Description: unit.Description,
		LoadState:   unit.LoadState,
		ActiveState: unit.ActiveState,
		SubState:    unit.SubState,
	}
}

func toServiceDetail(detail systemd.UnitDetail) serviceDetail {
	return serviceDetail{
		serviceSummary: toServiceSummary(detail.Unit),
		UnitFileState:  detail.UnitFileState,
		FragmentPath:   detail.FragmentPath,
		MainPID:        detail.MainPID,
		StartedAt:      detail.StartedAt,
		DocURLs:        detail.DocURLs,
		Triggers:       detail.Triggers,
	}
}

// Start 处理 POST /services/{name}/start。
func (h *ServicesHandler) Start(w http.ResponseWriter, r *http.Request) {
	h.control(w, r, "start", audit.ActionServiceStart)
}

// Stop 处理 POST /services/{name}/stop。
func (h *ServicesHandler) Stop(w http.ResponseWriter, r *http.Request) {
	h.control(w, r, "stop", audit.ActionServiceStop)
}

// Restart 处理 POST /services/{name}/restart。
func (h *ServicesHandler) Restart(w http.ResponseWriter, r *http.Request) {
	h.control(w, r, "restart", audit.ActionServiceRestart)
}

func (h *ServicesHandler) control(w http.ResponseWriter, r *http.Request, action string, auditAction audit.Action) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "SERVICES_UNAVAILABLE", "systemd 服务接入未启用", nil)
		return
	}
	name := chi.URLParam(r, "name")

	err := h.service.ControlUnit(r.Context(), name, action)
	if err != nil {
		recordMutateAudit(r, h.auditSvc, h.logger, auditAction, "service", name, audit.ResultFailure, map[string]any{"error": err.Error()})
		switch {
		case errors.Is(err, systemd.ErrInvalidUnitName):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "单元名称不合法", map[string]string{"field": "name"})
		case errors.Is(err, systemd.ErrUnitNotFound):
			WriteError(w, r, http.StatusNotFound, "SERVICE_NOT_FOUND", "service 单元不存在", nil)
		default:
			WriteError(w, r, http.StatusInternalServerError, "CONTROL_SERVICE_FAILED", "控制 service 失败", nil)
		}
		return
	}

	recordMutateAudit(r, h.auditSvc, h.logger, auditAction, "service", name, audit.ResultSuccess, nil)
	WriteData(w, r, http.StatusOK, map[string]bool{"success": true})
}
