package audit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const (
	defaultListLimit = 50
	maxListLimit     = 200
)

// ServiceConfig 保存审计服务初始化配置。
type ServiceConfig struct {
	Store  Store
	Now    func() time.Time
	Logger *slog.Logger
}

// Service 负责审计事件的写入与查询。
type Service struct {
	store  Store
	now    func() time.Time
	logger *slog.Logger
}

// NewService 创建审计服务。Store 为 nil 时返回 nil，调用方需要显式处理。
func NewService(config ServiceConfig) *Service {
	if config.Store == nil {
		return nil
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	logger := config.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		store:  config.Store,
		now:    now,
		logger: logger,
	}
}

// Append 写入一条审计事件，自动补 ID 与 OccurredAt。
// 校验失败立刻返回错误；store 写失败时记录 error 日志并把错误返回给调用方，
// 由 handler 决定是否阻断业务（默认不阻断业务，但要把错误推到日志便于运维感知）。
func (s *Service) Append(ctx context.Context, input AppendInput) (Event, error) {
	if s == nil {
		return Event{}, nil
	}
	if !ValidAction(input.Action) {
		return Event{}, fmt.Errorf("%w: %q", ErrInvalidAction, string(input.Action))
	}
	if !ValidResult(input.Result) {
		return Event{}, fmt.Errorf("%w: %q", ErrInvalidResult, string(input.Result))
	}

	id, err := newEventID()
	if err != nil {
		return Event{}, fmt.Errorf("generate audit event id: %w", err)
	}
	event := Event{
		ID:            id,
		OccurredAt:    s.now().UTC(),
		ActorID:       strings.TrimSpace(input.ActorID),
		ActorUsername: strings.TrimSpace(input.ActorUsername),
		Action:        input.Action,
		TargetType:    strings.TrimSpace(input.TargetType),
		TargetID:      strings.TrimSpace(input.TargetID),
		Result:        input.Result,
		Metadata:      input.Metadata,
		RemoteAddr:    strings.TrimSpace(input.RemoteAddr),
		UserAgent:     strings.TrimSpace(input.UserAgent),
	}
	if err := s.store.Append(ctx, event); err != nil {
		s.logger.Error("audit append failed",
			"action", string(event.Action),
			"result", string(event.Result),
			"actor_id", event.ActorID,
			"error", err,
		)
		return Event{}, fmt.Errorf("append audit event: %w", err)
	}
	return event, nil
}

// List 按时间倒序返回审计事件。Limit 与时间范围由 Service 限幅。
func (s *Service) List(ctx context.Context, input ListInput) (ListResult, error) {
	if s == nil {
		return ListResult{}, nil
	}
	limit := input.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	if input.Action != "" && !ValidAction(input.Action) {
		return ListResult{}, fmt.Errorf("%w: %q", ErrInvalidAction, string(input.Action))
	}
	normalized := ListInput{
		Limit:   limit,
		Cursor:  strings.TrimSpace(input.Cursor),
		Action:  input.Action,
		ActorID: strings.TrimSpace(input.ActorID),
		From:    input.From.UTC(),
		To:      input.To.UTC(),
	}
	return s.store.List(ctx, normalized)
}

func newEventID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return "evt_" + hex.EncodeToString(raw[:]), nil
}
