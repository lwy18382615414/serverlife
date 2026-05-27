package sqlite

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"serverlite/internal/audit"
)

// auditTimeFormat 是固定宽度的 UTC 时间格式，保证 occurred_at 字符串排序与
// 时间排序一致，便于按时间倒序游标分页（RFC3339Nano 因尾部精度可变会破坏排序）。
const auditTimeFormat = "2006-01-02T15:04:05.000000000Z07:00"

// AuditStore 使用 SQLite 持久化审计事件。
type AuditStore struct {
	db  *sql.DB
	now func() time.Time
}

// Audit 返回与 Store 共享同一连接的 AuditStore（迁移已在 Open 中跑过）。
func (s *Store) Audit() *AuditStore {
	return &AuditStore{db: s.db, now: s.now}
}

// Append 插入一条审计事件。
func (a *AuditStore) Append(ctx context.Context, event audit.Event) error {
	if event.ID == "" {
		return errors.New("audit event id is empty")
	}
	metadata, err := encodeMetadata(event.Metadata)
	if err != nil {
		return fmt.Errorf("encode audit metadata: %w", err)
	}
	_, err = a.db.ExecContext(ctx, `
		INSERT INTO audit_events (
			id, occurred_at, actor_id, actor_username, action,
			target_type, target_id, result, metadata, remote_addr, user_agent
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		event.ID,
		formatAuditTime(event.OccurredAt),
		event.ActorID,
		event.ActorUsername,
		string(event.Action),
		event.TargetType,
		event.TargetID,
		string(event.Result),
		metadata,
		event.RemoteAddr,
		event.UserAgent,
	)
	if err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}
	return nil
}

// List 按 OccurredAt DESC、ID DESC 返回事件，支持游标分页与过滤。
func (a *AuditStore) List(ctx context.Context, input audit.ListInput) (audit.ListResult, error) {
	limit := input.Limit
	if limit <= 0 {
		return audit.ListResult{}, errors.New("audit list limit must be positive")
	}

	conditions := []string{"1 = 1"}
	args := make([]any, 0, 6)
	if input.Action != "" {
		conditions = append(conditions, "action = ?")
		args = append(args, string(input.Action))
	}
	if input.ActorID != "" {
		conditions = append(conditions, "actor_id = ?")
		args = append(args, input.ActorID)
	}
	if !input.From.IsZero() {
		conditions = append(conditions, "occurred_at >= ?")
		args = append(args, formatAuditTime(input.From))
	}
	if !input.To.IsZero() {
		conditions = append(conditions, "occurred_at < ?")
		args = append(args, formatAuditTime(input.To))
	}
	if input.Cursor != "" {
		occurredAt, id, err := decodeAuditCursor(input.Cursor)
		if err != nil {
			return audit.ListResult{}, fmt.Errorf("invalid cursor: %w", err)
		}
		conditions = append(conditions, "(occurred_at < ? OR (occurred_at = ? AND id < ?))")
		formatted := formatAuditTime(occurredAt)
		args = append(args, formatted, formatted, id)
	}

	// 多取一条用于判断是否还有更多。
	query := fmt.Sprintf(`
		SELECT id, occurred_at, actor_id, actor_username, action,
			target_type, target_id, result, metadata, remote_addr, user_agent
		FROM audit_events
		WHERE %s
		ORDER BY occurred_at DESC, id DESC
		LIMIT ?
	`, strings.Join(conditions, " AND "))
	args = append(args, limit+1)

	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return audit.ListResult{}, fmt.Errorf("query audit events: %w", err)
	}
	defer rows.Close()

	events := make([]audit.Event, 0, limit)
	for rows.Next() {
		event, err := scanAuditEvent(rows)
		if err != nil {
			return audit.ListResult{}, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return audit.ListResult{}, fmt.Errorf("iterate audit events: %w", err)
	}

	result := audit.ListResult{Events: events}
	if len(events) > limit {
		result.Events = events[:limit]
		last := result.Events[limit-1]
		result.NextCursor = encodeAuditCursor(last.OccurredAt, last.ID)
		result.HasMore = true
	}
	return result, nil
}

func scanAuditEvent(rows *sql.Rows) (audit.Event, error) {
	var (
		event        audit.Event
		occurredAt   string
		action       string
		result       string
		metadataJSON string
	)
	if err := rows.Scan(
		&event.ID,
		&occurredAt,
		&event.ActorID,
		&event.ActorUsername,
		&action,
		&event.TargetType,
		&event.TargetID,
		&result,
		&metadataJSON,
		&event.RemoteAddr,
		&event.UserAgent,
	); err != nil {
		return audit.Event{}, fmt.Errorf("scan audit event: %w", err)
	}
	parsed, err := parseAuditTime(occurredAt)
	if err != nil {
		return audit.Event{}, err
	}
	event.OccurredAt = parsed
	event.Action = audit.Action(action)
	event.Result = audit.Result(result)
	metadata, err := decodeMetadata(metadataJSON)
	if err != nil {
		return audit.Event{}, err
	}
	event.Metadata = metadata
	return event, nil
}

func encodeMetadata(metadata map[string]any) (string, error) {
	if len(metadata) == 0 {
		return "{}", nil
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func decodeMetadata(raw string) (map[string]any, error) {
	if raw == "" || raw == "{}" {
		return nil, nil
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return nil, fmt.Errorf("decode audit metadata: %w", err)
	}
	return metadata, nil
}

func formatAuditTime(value time.Time) string {
	return value.UTC().Format(auditTimeFormat)
}

func parseAuditTime(value string) (time.Time, error) {
	parsed, err := time.Parse(auditTimeFormat, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse audit time: %w", err)
	}
	return parsed.UTC(), nil
}

func encodeAuditCursor(occurredAt time.Time, id string) string {
	raw := formatAuditTime(occurredAt) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeAuditCursor(value string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return time.Time{}, "", err
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", errors.New("malformed cursor")
	}
	parsed, err := parseAuditTime(parts[0])
	if err != nil {
		return time.Time{}, "", err
	}
	return parsed, parts[1], nil
}
