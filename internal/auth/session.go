package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const tokenBytes = 32

// ErrSessionNotFound 表示会话 Token 不存在或已过期。
var ErrSessionNotFound = errors.New("session not found or expired")

// Session 表示一次已建立的网关会话。
//
// 远程模式（IsLocal=false）下，SSHClient 是承载该会话的物理 SSH 连接；销毁会话必须
// 关闭它。本地模式（IsLocal=true）下，SSHClient 为 nil，业务层会回退到本地执行。
type Session struct {
	// Token 是会话明文 Token（仅在创建时返回，写入浏览器 Cookie）。
	Token string
	// CSRFToken 是与该会话绑定的 CSRF Token。
	CSRFToken string
	// IsLocal 标识本地管理模式。
	IsLocal bool
	// SSHClient 是远程模式下的 SSH 客户端连接。
	SSHClient *ssh.Client
	// HostInfo 是展示用的主机标识，例如 "root@192.168.1.100:22" 或 "Local Host"。
	HostInfo string
	// RemoteAddr 是登录请求来源地址，写入审计日志。
	RemoteAddr string
	// CreatedAt 是会话建立时间（UTC）。
	CreatedAt time.Time
	// ExpiresAt 是会话过期时间（UTC）。
	ExpiresAt time.Time
}

// SessionManager 维护进程内的会话集合，并在销毁或过期时关闭底层 SSH 连接。
type SessionManager struct {
	mu       sync.RWMutex
	sessions map[[32]byte]*Session
	now      func() time.Time
	ttl      time.Duration

	stopOnce sync.Once
	stopCh   chan struct{}
}

// SessionManagerConfig 提供 SessionManager 构造参数。
type SessionManagerConfig struct {
	// TTL 是默认会话存活时长，<=0 时使用 24 小时。
	TTL time.Duration
	// SweepInterval 是过期清理的轮询间隔，<=0 时使用 1 分钟。
	SweepInterval time.Duration
	// Now 可用于测试注入时钟，默认 time.Now。
	Now func() time.Time
}

// NewSessionManager 创建会话管理器并启动后台过期清理协程。
func NewSessionManager(config SessionManagerConfig) *SessionManager {
	ttl := config.TTL
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	sweep := config.SweepInterval
	if sweep <= 0 {
		sweep = time.Minute
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	manager := &SessionManager{
		sessions: make(map[[32]byte]*Session),
		now:      now,
		ttl:      ttl,
		stopCh:   make(chan struct{}),
	}
	go manager.sweepLoop(sweep)
	return manager
}

// DefaultTTL 返回构造时配置的会话存活时长。
func (m *SessionManager) DefaultTTL() time.Duration {
	return m.ttl
}

// NewSessionToken 创建一个不可预测的明文 Token。
func NewSessionToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// HashSessionToken 返回 token 的 SHA256 hex 摘要，仅用于日志/调试展示。
func HashSessionToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// CreateSession 写入一条新会话并返回它。返回的 Session.Token 是仅在响应中可见的明文 Token。
//
// 调用方须保证 sshClient 与 IsLocal 配合一致：
//   - IsLocal=true 时 sshClient 必须为 nil；
//   - IsLocal=false 时 sshClient 不能为 nil，否则鉴权中间件无法注入连接。
func (m *SessionManager) CreateSession(sshClient *ssh.Client, hostInfo string, isLocal bool, remoteAddr string) (*Session, error) {
	token, err := NewSessionToken()
	if err != nil {
		return nil, err
	}
	csrfToken, err := NewSessionToken()
	if err != nil {
		return nil, err
	}
	createdAt := m.now().UTC()
	session := &Session{
		Token:      token,
		CSRFToken:  csrfToken,
		IsLocal:    isLocal,
		SSHClient:  sshClient,
		HostInfo:   hostInfo,
		RemoteAddr: remoteAddr,
		CreatedAt:  createdAt,
		ExpiresAt:  createdAt.Add(m.ttl).UTC(),
	}
	hash := sha256.Sum256([]byte(token))
	m.mu.Lock()
	m.sessions[hash] = session
	m.mu.Unlock()
	return session, nil
}

// GetSession 按明文 Token 查找会话；过期会话会被即时驱逐并关闭 SSH 连接。
func (m *SessionManager) GetSession(token string) (*Session, bool) {
	if token == "" {
		return nil, false
	}
	hash := sha256.Sum256([]byte(token))
	m.mu.RLock()
	session, ok := m.sessions[hash]
	m.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if !m.now().Before(session.ExpiresAt) {
		m.evict(hash)
		return nil, false
	}
	return session, true
}

// DestroySession 删除会话并安全关闭底层 SSH 连接。返回是否真正命中过会话。
func (m *SessionManager) DestroySession(token string) bool {
	if token == "" {
		return false
	}
	hash := sha256.Sum256([]byte(token))
	return m.evict(hash)
}

// Close 关闭所有会话并停止后台清理协程。进程退出前必须调用。
func (m *SessionManager) Close() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
	m.mu.Lock()
	for hash, session := range m.sessions {
		closeClient(session)
		delete(m.sessions, hash)
	}
	m.mu.Unlock()
}

func (m *SessionManager) evict(hash [32]byte) bool {
	m.mu.Lock()
	session, ok := m.sessions[hash]
	if ok {
		delete(m.sessions, hash)
	}
	m.mu.Unlock()
	if !ok {
		return false
	}
	closeClient(session)
	return true
}

func (m *SessionManager) sweepLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.sweepExpired()
		}
	}
}

func (m *SessionManager) sweepExpired() {
	now := m.now()
	m.mu.Lock()
	expired := make([]*Session, 0)
	for hash, session := range m.sessions {
		if !now.Before(session.ExpiresAt) {
			expired = append(expired, session)
			delete(m.sessions, hash)
		}
	}
	m.mu.Unlock()
	for _, session := range expired {
		closeClient(session)
	}
}

func closeClient(session *Session) {
	if session == nil || session.SSHClient == nil {
		return
	}
	// SSH Close 可能因连接已断开而报错，这里允许忽略：销毁路径只关心释放资源。
	_ = session.SSHClient.Close()
}

// 兼容旧接口：保留 ErrInvalidToken 以便 API 层 errors.Is 匹配。
var ErrInvalidToken = errors.New("invalid session token")

// ensureRandRead 在测试中可注入；当前未使用，但保留以备扩展。
var _ = context.Background
