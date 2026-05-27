package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"serverlite/internal/auth"
)

const timeFormat = time.RFC3339Nano

// Store 使用 SQLite 持久化主机簿、Host Key 信任库与审计日志。
// 已彻底移除用户表/会话表——网关无凭证持久化，会话仅存活在内存的 SessionManager 中。
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// Open 打开 SQLite 数据库并执行向前迁移。
func Open(ctx context.Context, path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("sqlite database path is empty")
	}
	if path != ":memory:" {
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create sqlite directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	db.SetMaxOpenConns(1)

	store := &Store{
		db:  db,
		now: time.Now,
	}
	if err := store.migrate(ctx); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			return nil, fmt.Errorf("migrate sqlite database: %w; close sqlite database: %v", err, closeErr)
		}
		return nil, fmt.Errorf("migrate sqlite database: %w", err)
	}

	return store, nil
}

// Close 关闭底层 SQLite 连接。
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	// 早期版本曾创建 auth_users / auth_sessions，无状态网关重构后不再使用，直接 DROP。
	// 后续新增表请追加 statement，禁止 in-place 修改已发布的迁移语句。
	statements := []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA busy_timeout = 5000`,
		`DROP TABLE IF EXISTS auth_sessions`,
		`DROP TABLE IF EXISTS auth_users`,
		`CREATE TABLE IF NOT EXISTS hosts (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			host TEXT NOT NULL,
			port INTEGER NOT NULL DEFAULT 22,
			username TEXT NOT NULL,
			remark TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(host, port, username)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_hosts_created_at ON hosts(created_at)`,
		`CREATE TABLE IF NOT EXISTS known_host_keys (
			host TEXT NOT NULL,
			port INTEGER NOT NULL,
			key_type TEXT NOT NULL,
			fingerprint TEXT NOT NULL,
			first_seen TEXT NOT NULL,
			PRIMARY KEY (host, port)
		)`,
		`CREATE TABLE IF NOT EXISTS audit_events (
			id TEXT PRIMARY KEY,
			occurred_at TEXT NOT NULL,
			actor_id TEXT NOT NULL DEFAULT '',
			actor_username TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			target_type TEXT NOT NULL DEFAULT '',
			target_id TEXT NOT NULL DEFAULT '',
			result TEXT NOT NULL,
			metadata TEXT NOT NULL DEFAULT '{}',
			remote_addr TEXT NOT NULL DEFAULT '',
			user_agent TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_events_occurred_at ON audit_events(occurred_at DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_events_action ON audit_events(action)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_events_target ON audit_events(target_type, target_id)`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("execute migration statement: %w", err)
		}
	}
	return nil
}

// CreateHost 新增一条主机簿条目。
func (s *Store) CreateHost(ctx context.Context, input auth.CreateHostInput) (auth.Host, error) {
	normalized, err := normalizeCreateHost(input)
	if err != nil {
		return auth.Host{}, err
	}
	id, err := newID("host")
	if err != nil {
		return auth.Host{}, err
	}
	createdAt := s.now().UTC()
	host := auth.Host{
		ID:        id,
		Name:      normalized.Name,
		Host:      normalized.Host,
		Port:      normalized.Port,
		Username:  normalized.Username,
		Remark:    normalized.Remark,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO hosts (id, name, host, port, username, remark, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, host.ID, host.Name, host.Host, host.Port, host.Username, host.Remark, formatTime(host.CreatedAt), formatTime(host.UpdatedAt))
	if err != nil {
		if isConstraintError(err) {
			return auth.Host{}, auth.ErrHostAlreadyExists
		}
		return auth.Host{}, fmt.Errorf("insert host: %w", err)
	}
	return host, nil
}

// UpdateHost 修改主机簿条目，仅允许修改 name 与 remark。
func (s *Store) UpdateHost(ctx context.Context, id string, input auth.UpdateHostInput) (auth.Host, error) {
	host, err := s.GetHost(ctx, id)
	if err != nil {
		return auth.Host{}, err
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || len([]rune(name)) > 80 {
			return auth.Host{}, auth.ErrInvalidHostInput
		}
		host.Name = name
	}
	if input.Remark != nil {
		remark := strings.TrimSpace(*input.Remark)
		if len([]rune(remark)) > 200 {
			return auth.Host{}, auth.ErrInvalidHostInput
		}
		host.Remark = remark
	}
	host.UpdatedAt = s.now().UTC()
	_, err = s.db.ExecContext(ctx, `
		UPDATE hosts SET name = ?, remark = ?, updated_at = ? WHERE id = ?
	`, host.Name, host.Remark, formatTime(host.UpdatedAt), host.ID)
	if err != nil {
		return auth.Host{}, fmt.Errorf("update host: %w", err)
	}
	return host, nil
}

// DeleteHost 删除一条主机簿条目；不存在视为成功。
func (s *Store) DeleteHost(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return auth.ErrInvalidHostInput
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM hosts WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete host: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read delete host result: %w", err)
	}
	if affected == 0 {
		return auth.ErrHostNotFound
	}
	return nil
}

// GetHost 按 ID 查询主机簿条目。
func (s *Store) GetHost(ctx context.Context, id string) (auth.Host, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, name, host, port, username, remark, created_at, updated_at FROM hosts WHERE id = ?`, id)
	host, err := scanHost(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return auth.Host{}, auth.ErrHostNotFound
		}
		return auth.Host{}, err
	}
	return host, nil
}

// ListHosts 返回所有主机簿条目，按创建时间升序。
func (s *Store) ListHosts(ctx context.Context) ([]auth.Host, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, host, port, username, remark, created_at, updated_at FROM hosts ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("query hosts: %w", err)
	}
	defer rows.Close()
	var list []auth.Host
	for rows.Next() {
		host, err := scanHost(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, host)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate hosts: %w", err)
	}
	return list, nil
}

// GetHostKey 查询某主机的已信任 Host Key 指纹。
func (s *Store) GetHostKey(ctx context.Context, host string, port int) (auth.KnownHostKey, error) {
	row := s.db.QueryRowContext(ctx, `SELECT host, port, key_type, fingerprint, first_seen FROM known_host_keys WHERE host = ? AND port = ?`, host, port)
	var entry auth.KnownHostKey
	var firstSeen string
	if err := row.Scan(&entry.Host, &entry.Port, &entry.KeyType, &entry.Fingerprint, &firstSeen); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return auth.KnownHostKey{}, auth.ErrHostKeyNotFound
		}
		return auth.KnownHostKey{}, fmt.Errorf("query known host key: %w", err)
	}
	parsed, err := parseTime(firstSeen)
	if err != nil {
		return auth.KnownHostKey{}, err
	}
	entry.FirstSeen = parsed
	return entry, nil
}

// TrustHostKey 写入或覆盖已信任的 Host Key 指纹。
//
// 当前实现仅在 GetHostKey 返回 ErrHostKeyNotFound 时被 SSHDialer 调用；
// 指纹冲突场景由 Dialer 主动拒绝，不会走到 TrustHostKey。
func (s *Store) TrustHostKey(ctx context.Context, entry auth.KnownHostKey) error {
	if entry.Host == "" || entry.Port <= 0 || entry.Fingerprint == "" || entry.KeyType == "" {
		return auth.ErrInvalidHostInput
	}
	if entry.FirstSeen.IsZero() {
		entry.FirstSeen = s.now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO known_host_keys (host, port, key_type, fingerprint, first_seen)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(host, port) DO UPDATE SET key_type = excluded.key_type, fingerprint = excluded.fingerprint, first_seen = excluded.first_seen
	`, entry.Host, entry.Port, entry.KeyType, entry.Fingerprint, formatTime(entry.FirstSeen))
	if err != nil {
		return fmt.Errorf("upsert known host key: %w", err)
	}
	return nil
}

// DeleteHostKey 删除指定主机的信任记录（用于人工撤销）。
func (s *Store) DeleteHostKey(ctx context.Context, host string, port int) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM known_host_keys WHERE host = ? AND port = ?`, host, port)
	if err != nil {
		return fmt.Errorf("delete known host key: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanHost(scanner rowScanner) (auth.Host, error) {
	var host auth.Host
	var createdAt, updatedAt string
	if err := scanner.Scan(&host.ID, &host.Name, &host.Host, &host.Port, &host.Username, &host.Remark, &createdAt, &updatedAt); err != nil {
		return auth.Host{}, err
	}
	parsedCreated, err := parseTime(createdAt)
	if err != nil {
		return auth.Host{}, err
	}
	parsedUpdated, err := parseTime(updatedAt)
	if err != nil {
		return auth.Host{}, err
	}
	host.CreatedAt = parsedCreated
	host.UpdatedAt = parsedUpdated
	return host, nil
}

func normalizeCreateHost(input auth.CreateHostInput) (auth.CreateHostInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Host = strings.TrimSpace(input.Host)
	input.Username = strings.TrimSpace(input.Username)
	input.Remark = strings.TrimSpace(input.Remark)
	if input.Name == "" || input.Host == "" || input.Username == "" {
		return auth.CreateHostInput{}, auth.ErrInvalidHostInput
	}
	if input.Port <= 0 || input.Port > 65535 {
		return auth.CreateHostInput{}, auth.ErrInvalidHostInput
	}
	if len([]rune(input.Name)) > 80 || len(input.Host) > 253 || len(input.Username) > 64 || len([]rune(input.Remark)) > 200 {
		return auth.CreateHostInput{}, auth.ErrInvalidHostInput
	}
	if strings.ContainsAny(input.Host, " \t\r\n") || strings.ContainsAny(input.Username, " \t\r\n") {
		return auth.CreateHostInput{}, auth.ErrInvalidHostInput
	}
	return input, nil
}

func formatTime(value time.Time) string {
	return value.UTC().Format(timeFormat)
}

func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(timeFormat, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse sqlite time: %w", err)
	}
	return parsed.UTC(), nil
}

func isConstraintError(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "constraint")
}
