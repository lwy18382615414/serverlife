package api

import (
	"context"
	"log/slog"
	"net/http"

	"serverlite/internal/audit"
)

// recordAuditEvent 是 handler 调 audit.Service.Append 的统一封装：
// 审计失败不应阻断业务，只记录 warn 日志，避免 store 暂时不可用时影响主流程。
func recordAuditEvent(ctx context.Context, service *audit.Service, logger *slog.Logger, input audit.AppendInput) {
	if service == nil {
		return
	}
	if _, err := service.Append(ctx, input); err != nil {
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("record audit event failed",
			"action", string(input.Action),
			"result", string(input.Result),
			"actor_id", input.ActorID,
			"target_type", input.TargetType,
			"target_id", input.TargetID,
			"error", err,
		)
	}
}

// requestAudit 从请求中抽取 RemoteAddr 与 UserAgent。
func requestAudit(r *http.Request) (string, string) {
	return r.RemoteAddr, r.Header.Get("User-Agent")
}

// recordMutateAudit 封装了 mutating 操作的审计记录，自动从请求/上下文中抽取 Actor、RemoteAddr 与 UserAgent。
func recordMutateAudit(r *http.Request, service *audit.Service, logger *slog.Logger, action audit.Action, targetType, targetID string, result audit.Result, metadata map[string]any) {
	remoteAddr, userAgent := requestAudit(r)
	var actorID, actorUsername string
	if subject, ok := AuthSubjectFromContext(r.Context()); ok && subject.Session != nil {
		actorUsername = subject.Session.HostInfo
		actorID = subject.Session.HostInfo
	}
	recordAuditEvent(r.Context(), service, logger, audit.AppendInput{
		ActorID:       actorID,
		ActorUsername: actorUsername,
		Action:        action,
		TargetType:    targetType,
		TargetID:      targetID,
		Result:        result,
		Metadata:      metadata,
		RemoteAddr:    remoteAddr,
		UserAgent:     userAgent,
	})
}
