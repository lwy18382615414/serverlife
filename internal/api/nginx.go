package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"serverlite/internal/audit"
	"serverlite/internal/service/nginx"
)

// NginxHandler 提供 Nginx 站点配置的视图与控制接口。
type NginxHandler struct {
	service  *nginx.Service
	auditSvc *audit.Service
	logger   *slog.Logger
}

// NewNginxHandler 创建 Nginx API 处理程序。
func NewNginxHandler(service *nginx.Service, auditSvc *audit.Service, logger *slog.Logger) *NginxHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &NginxHandler{
		service:  service,
		auditSvc: auditSvc,
		logger:   logger,
	}
}

type siteSummary struct {
	Name        string   `json:"name"`
	Filename    string   `json:"filename"`
	Domains     []string `json:"domains"`
	Ports       []int    `json:"ports"`
	SSL         bool     `json:"ssl"`
	SSLCertPath string   `json:"ssl_cert_path,omitempty"`
	ProxyPass   []string `json:"proxy_pass,omitempty"`
	Root        string   `json:"root,omitempty"`
	Enabled     bool     `json:"enabled"`
}

type siteConfigResponse struct {
	Config string `json:"config"`
}

// List 处理 GET /nginx/sites。
func (h *NginxHandler) List(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "NGINX_UNAVAILABLE", "Nginx 服务未启用", nil)
		return
	}

	sites, err := h.service.ListSites(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "LIST_SITES_FAILED", "读取 Nginx 站点列表失败", nil)
		return
	}

	response := make([]siteSummary, 0, len(sites))
	for _, s := range sites {
		response = append(response, toSiteSummary(s))
	}
	WriteData(w, r, http.StatusOK, response)
}

// GetConfig 处理 GET /nginx/sites/{filename}/config。
func (h *NginxHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "NGINX_UNAVAILABLE", "Nginx 服务未启用", nil)
		return
	}

	filename := chi.URLParam(r, "filename")
	configText, err := h.service.GetSiteConfig(r.Context(), filename)
	if err != nil {
		switch {
		case errors.Is(err, nginx.ErrSiteNotFound):
			WriteError(w, r, http.StatusNotFound, "SITE_NOT_FOUND", "站点配置文件不存在", nil)
		case errors.Is(err, nginx.ErrInvalidSiteFilename):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "配置文件名称不合法", map[string]string{"field": "filename"})
		default:
			WriteError(w, r, http.StatusInternalServerError, "GET_SITE_CONFIG_FAILED", "获取站点配置内容失败", nil)
		}
		return
	}

	WriteData(w, r, http.StatusOK, siteConfigResponse{Config: configText})
}

func toSiteSummary(s nginx.Site) siteSummary {
	return siteSummary{
		Name:        s.Name,
		Filename:    s.Filename,
		Domains:     s.Domains,
		Ports:       s.Ports,
		SSL:         s.SSL,
		SSLCertPath: s.SSLCertPath,
		ProxyPass:   s.ProxyPass,
		Root:        s.Root,
		Enabled:     s.Enabled,
	}
}

type updateConfigPayload struct {
	Config string `json:"config"`
}

// UpdateConfig 处理 POST /nginx/sites/{filename}/config?confirm={filename}。
func (h *NginxHandler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "NGINX_UNAVAILABLE", "Nginx 服务未启用", nil)
		return
	}
	filename := chi.URLParam(r, "filename")

	if err := RequireConfirm(r, filename); err != nil {
		WriteConfirmRequired(w, r, filename)
		return
	}

	var payload updateConfigPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", "请求 JSON 不合法", nil)
		return
	}

	err := h.service.UpdateSiteConfig(r.Context(), filename, payload.Config)
	if err != nil {
		recordMutateAudit(r, h.auditSvc, h.logger, audit.ActionNginxSiteUpdate, "nginx_site", filename, audit.ResultFailure, map[string]any{"error": err.Error()})
		switch {
		case errors.Is(err, nginx.ErrSiteNotFound):
			WriteError(w, r, http.StatusNotFound, "SITE_NOT_FOUND", "站点配置文件不存在", nil)
		case errors.Is(err, nginx.ErrInvalidSiteFilename):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "配置文件名称不合法", map[string]string{"field": "filename"})
		default:
			WriteError(w, r, http.StatusInternalServerError, "UPDATE_SITE_CONFIG_FAILED", err.Error(), nil)
		}
		return
	}

	recordMutateAudit(r, h.auditSvc, h.logger, audit.ActionNginxSiteUpdate, "nginx_site", filename, audit.ResultSuccess, nil)
	WriteData(w, r, http.StatusOK, map[string]bool{"success": true})
}

// Delete 处理 DELETE /nginx/sites/{filename}?confirm={filename}。
func (h *NginxHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "NGINX_UNAVAILABLE", "Nginx 服务未启用", nil)
		return
	}
	filename := chi.URLParam(r, "filename")

	if err := RequireConfirm(r, filename); err != nil {
		WriteConfirmRequired(w, r, filename)
		return
	}

	err := h.service.DeleteSite(r.Context(), filename)
	if err != nil {
		recordMutateAudit(r, h.auditSvc, h.logger, audit.ActionNginxSiteDelete, "nginx_site", filename, audit.ResultFailure, map[string]any{"error": err.Error()})
		switch {
		case errors.Is(err, nginx.ErrSiteNotFound):
			WriteError(w, r, http.StatusNotFound, "SITE_NOT_FOUND", "站点配置文件不存在", nil)
		case errors.Is(err, nginx.ErrInvalidSiteFilename):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "配置文件名称不合法", map[string]string{"field": "filename"})
		default:
			WriteError(w, r, http.StatusInternalServerError, "DELETE_SITE_FAILED", "删除 Nginx 站点配置失败", nil)
		}
		return
	}

	recordMutateAudit(r, h.auditSvc, h.logger, audit.ActionNginxSiteDelete, "nginx_site", filename, audit.ResultSuccess, nil)
	w.WriteHeader(http.StatusNoContent)
}
