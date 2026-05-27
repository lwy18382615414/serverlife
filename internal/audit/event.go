// Package audit 实现面板的审计日志：所有 mutating 操作都通过 Service.Append
// 同步落库，便于追溯"谁、什么时候、对什么资源、做了什么"。
//
// 注意：审计写入应当与业务操作处在同一请求生命周期内同步执行，避免业务成功
// 但审计丢失。Service 不会做异步缓冲，调用方需要自己控制错误传播策略。
package audit

import (
	"errors"
	"time"
)

// Action 描述一次审计事件对应的动作。命名约定为 `domain.verb`，例如
// `auth.login`、`user.create`。新增动作请在本文件集中登记，避免散落字符串。
type Action string

const (
	// ActionAuthLogin 表示一次登录尝试（无论成功或失败）。
	ActionAuthLogin Action = "auth.login"
	// ActionAuthLogout 表示一次主动登出。
	ActionAuthLogout Action = "auth.logout"
	// ActionAuthThrottled 表示登录请求被限流锁定。
	ActionAuthThrottled Action = "auth.throttled"
	// ActionHostKeyTrust 表示新主机 Host Key 指纹被 TOFU 信任并写入信任库。
	ActionHostKeyTrust Action = "host_key.trust"
	// ActionHostKeyMismatch 表示远端 Host Key 指纹与信任库不一致（潜在 MITM 告警）。
	ActionHostKeyMismatch Action = "host_key.mismatch"
	// ActionHostCreate 表示主机簿新增条目。
	ActionHostCreate Action = "host.create"
	// ActionHostUpdate 表示主机簿条目更新。
	ActionHostUpdate Action = "host.update"
	// ActionHostDelete 表示主机簿条目删除。
	ActionHostDelete Action = "host.delete"

	// ActionServiceStart 表示启动 systemd 服务。
	ActionServiceStart Action = "service.start"
	// ActionServiceStop 表示停止 systemd 服务。
	ActionServiceStop Action = "service.stop"
	// ActionServiceRestart 表示重启 systemd 服务。
	ActionServiceRestart Action = "service.restart"

	// ActionContainerStart 表示启动 Docker 容器。
	ActionContainerStart Action = "container.start"
	// ActionContainerStop 表示停止 Docker 容器。
	ActionContainerStop Action = "container.stop"
	// ActionContainerRestart 表示重启 Docker 容器。
	ActionContainerRestart Action = "container.restart"
	// ActionContainerDelete 表示删除 Docker 容器。
	ActionContainerDelete Action = "container.delete"

	// ActionNginxSiteCreate 表示创建 Nginx 站点配置。
	ActionNginxSiteCreate Action = "nginx_site.create"
	// ActionNginxSiteUpdate 表示更新 Nginx 站点配置。
	ActionNginxSiteUpdate Action = "nginx_site.update"
	// ActionNginxSiteDelete 表示删除 Nginx 站点配置。
	ActionNginxSiteDelete Action = "nginx_site.delete"
)

// Result 描述事件的最终状态。
type Result string

const (
	// ResultSuccess 表示动作执行成功。
	ResultSuccess Result = "success"
	// ResultFailure 表示动作执行失败（鉴权失败、约束冲突等）。
	ResultFailure Result = "failure"
)

// 校验错误。
var (
	// ErrInvalidAction 表示传入了未登记的动作。
	ErrInvalidAction = errors.New("invalid audit action")
	// ErrInvalidResult 表示传入了未登记的结果。
	ErrInvalidResult = errors.New("invalid audit result")
)

// Event 是一次已落库的审计事件。
type Event struct {
	// ID 是事件主键（`evt_<hex>` 形式）。
	ID string
	// OccurredAt 是事件发生时间，UTC。
	OccurredAt time.Time
	// ActorID 是触发动作的用户 ID，空字符串表示匿名 / 系统行为。
	ActorID string
	// ActorUsername 冗余记录用户名，避免后续查日志要 join。
	ActorUsername string
	// Action 是动作枚举。
	Action Action
	// TargetType 是被操作资源的类型（"user", "session"...）。
	TargetType string
	// TargetID 是被操作资源的 ID。
	TargetID string
	// Result 是动作结果。
	Result Result
	// Metadata 是额外上下文，序列化为 JSON 落盘。
	Metadata map[string]any
	// RemoteAddr 是请求来源 IP（含端口）。
	RemoteAddr string
	// UserAgent 是请求 UA 字符串。
	UserAgent string
}

// AppendInput 是 Service.Append 的入参。Service 会自动补 ID 与 OccurredAt。
type AppendInput struct {
	ActorID       string
	ActorUsername string
	Action        Action
	TargetType    string
	TargetID      string
	Result        Result
	Metadata      map[string]any
	RemoteAddr    string
	UserAgent     string
}

// ValidAction 判断 action 是否登记。
func ValidAction(action Action) bool {
	switch action {
	case ActionAuthLogin, ActionAuthLogout, ActionAuthThrottled,
		ActionHostKeyTrust, ActionHostKeyMismatch,
		ActionHostCreate, ActionHostUpdate, ActionHostDelete,
		ActionServiceStart, ActionServiceStop, ActionServiceRestart,
		ActionContainerStart, ActionContainerStop, ActionContainerRestart, ActionContainerDelete,
		ActionNginxSiteCreate, ActionNginxSiteUpdate, ActionNginxSiteDelete:
		return true
	}
	return false
}

// ValidResult 判断 result 是否登记。
func ValidResult(result Result) bool {
	switch result {
	case ResultSuccess, ResultFailure:
		return true
	}
	return false
}
