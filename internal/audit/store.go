package audit

import (
	"context"
	"time"
)

// ListInput 是 Service.List 的查询参数。
type ListInput struct {
	// Limit 期望返回的条数；Service 会做默认值与上限的限幅。
	Limit int
	// Cursor 是上次 List 返回的不透明游标；空表示从头开始。
	Cursor string
	// Action 可选过滤；空字符串表示不过滤。
	Action Action
	// ActorID 可选过滤；空字符串表示不过滤。
	ActorID string
	// From 可选时间下界（含），零值表示不限制。
	From time.Time
	// To 可选时间上界（不含），零值表示不限制。
	To time.Time
}

// ListResult 是分页查询的返回值。
type ListResult struct {
	Events     []Event
	NextCursor string
	HasMore    bool
}

// Store 是审计事件的持久化接口。实现者需要保证 Append 在返回前已经写入持久存储。
type Store interface {
	// Append 写入一条事件。Event.ID 与 Event.OccurredAt 由调用方设置。
	Append(ctx context.Context, event Event) error
	// List 按 OccurredAt DESC, ID DESC 排序返回事件，支持游标分页。
	List(ctx context.Context, input ListInput) (ListResult, error)
}
