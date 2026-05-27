package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"serverlite/internal/audit"
)

// AuditHandler 提供审计事件列表接口。
type AuditHandler struct {
	service *audit.Service
}

// NewAuditHandler 创建审计 API handler。
func NewAuditHandler(service *audit.Service) *AuditHandler {
	return &AuditHandler{service: service}
}

// auditEventResponse 是返回给客户端的审计事件 JSON。
type auditEventResponse struct {
	ID            string         `json:"id"`
	OccurredAt    time.Time      `json:"occurred_at"`
	ActorID       string         `json:"actor_id,omitempty"`
	ActorUsername string         `json:"actor_username,omitempty"`
	Action        string         `json:"action"`
	TargetType    string         `json:"target_type,omitempty"`
	TargetID      string         `json:"target_id,omitempty"`
	Result        string         `json:"result"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	RemoteAddr    string         `json:"remote_addr,omitempty"`
	UserAgent     string         `json:"user_agent,omitempty"`
}

// List 处理 GET /audit/events，按时间倒序返回事件并支持游标分页与过滤。
func (h *AuditHandler) List(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE", "审计服务未启用", nil)
		return
	}

	query := r.URL.Query()
	limit, err := parseAuditLimit(query.Get("limit"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "limit 参数不合法", map[string]string{"field": "limit"})
		return
	}
	from, err := parseAuditTimeParam(query.Get("from"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "from 参数应为 RFC3339 时间", map[string]string{"field": "from"})
		return
	}
	to, err := parseAuditTimeParam(query.Get("to"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "to 参数应为 RFC3339 时间", map[string]string{"field": "to"})
		return
	}

	result, err := h.service.List(r.Context(), audit.ListInput{
		Limit:   limit,
		Cursor:  query.Get("cursor"),
		Action:  audit.Action(query.Get("action")),
		ActorID: query.Get("actor_id"),
		From:    from,
		To:      to,
	})
	if err != nil {
		switch {
		case errors.Is(err, audit.ErrInvalidAction):
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "action 参数未登记", map[string]string{"field": "action"})
		default:
			WriteError(w, r, http.StatusInternalServerError, "LIST_AUDIT_FAILED", "读取审计事件失败", nil)
		}
		return
	}

	response := make([]auditEventResponse, 0, len(result.Events))
	for _, event := range result.Events {
		response = append(response, toAuditEventResponse(event))
	}
	WriteList(w, r, http.StatusOK, response, Page{
		Cursor:  result.NextCursor,
		HasMore: result.HasMore,
	})
}

func toAuditEventResponse(event audit.Event) auditEventResponse {
	return auditEventResponse{
		ID:            event.ID,
		OccurredAt:    event.OccurredAt,
		ActorID:       event.ActorID,
		ActorUsername: event.ActorUsername,
		Action:        string(event.Action),
		TargetType:    event.TargetType,
		TargetID:      event.TargetID,
		Result:        string(event.Result),
		Metadata:      event.Metadata,
		RemoteAddr:    event.RemoteAddr,
		UserAgent:     event.UserAgent,
	}
}

func parseAuditLimit(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, errors.New("invalid limit")
	}
	return value, nil
}

func parseAuditTimeParam(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}
