package api

import (
	"context"

	"serverlite/internal/auth"
)

type authContextKey struct{}

// AuthSubject 是当前请求通过认证后的会话。
//
// 注意：无状态网关不再有"用户"概念；该结构体只是 *auth.Session 的 Context 载体。
type AuthSubject struct {
	Session *auth.Session
}

func withAuthSubject(ctx context.Context, subject AuthSubject) context.Context {
	return context.WithValue(ctx, authContextKey{}, subject)
}

// AuthSubjectFromContext 从请求上下文读取当前会话。
func AuthSubjectFromContext(ctx context.Context) (AuthSubject, bool) {
	subject, ok := ctx.Value(authContextKey{}).(AuthSubject)
	if !ok || subject.Session == nil {
		return AuthSubject{}, false
	}
	return subject, true
}
