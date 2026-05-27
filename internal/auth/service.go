package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net"
	"strconv"
	"strings"
)

// 通用校验错误。
var (
	// ErrLocalModeDisabled 表示本地管理密码未配置，禁止本地登录。
	ErrLocalModeDisabled = errors.New("local mode disabled")
	// ErrInvalidLocalPassword 表示本地密码与 SERVERLITE_ADMIN_PASSWORD 不一致。
	ErrInvalidLocalPassword = errors.New("invalid local password")
	// ErrInvalidLoginInput 表示登录请求字段不合法。
	ErrInvalidLoginInput = errors.New("invalid login input")
)

// LocalAuthenticator 用一次性常量时间比较验证本地管理密码。
//
// 设计要点：
//   - 仅持有 SERVERLITE_ADMIN_PASSWORD 的明文（来自启动期环境变量），不落盘；
//   - 比较使用 subtle.ConstantTimeCompare，规避计时侧信道；
//   - 若密码未设置，本地模式整体禁用，调用方应在 UI 上隐藏 Tab 2。
type LocalAuthenticator struct {
	password []byte
}

// NewLocalAuthenticator 用给定明文密码创建本地认证器，password 为空表示禁用本地模式。
func NewLocalAuthenticator(password string) *LocalAuthenticator {
	if password == "" {
		return &LocalAuthenticator{}
	}
	return &LocalAuthenticator{password: []byte(password)}
}

// Enabled 报告本地管理模式是否启用。
func (a *LocalAuthenticator) Enabled() bool {
	return a != nil && len(a.password) > 0
}

// Verify 校验给定密码是否与配置一致；password 为空或本地模式未启用时返回对应错误。
func (a *LocalAuthenticator) Verify(password string) error {
	if !a.Enabled() {
		return ErrLocalModeDisabled
	}
	if password == "" {
		return ErrInvalidLocalPassword
	}
	candidate := []byte(password)
	// ConstantTimeCompare 要求等长，长度不等直接判失败。
	if len(candidate) != len(a.password) {
		return ErrInvalidLocalPassword
	}
	if subtle.ConstantTimeCompare(candidate, a.password) != 1 {
		return ErrInvalidLocalPassword
	}
	return nil
}

// ValidateRemoteHostInput 检查远程登录主机字段：去空格、限制长度、不允许换行。
func ValidateRemoteHostInput(host string, port int, username string) (string, int, string, error) {
	host = strings.TrimSpace(host)
	username = strings.TrimSpace(username)
	if host == "" || username == "" {
		return "", 0, "", ErrInvalidLoginInput
	}
	if len(host) > 253 || len(username) > 64 {
		return "", 0, "", ErrInvalidLoginInput
	}
	if strings.ContainsAny(host, " \t\r\n") || strings.ContainsAny(username, " \t\r\n") {
		return "", 0, "", ErrInvalidLoginInput
	}
	if port <= 0 || port > 65535 {
		return "", 0, "", ErrInvalidLoginInput
	}
	return host, port, username, nil
}

// FormatHostInfo 构造审计与展示用的 "user@host:port" 字符串。
func FormatHostInfo(username, host string, port int) string {
	return username + "@" + net.JoinHostPort(host, strconv.Itoa(port))
}

// SessionRevoker 提供 Logout/Close 时撤销会话的能力，便于在 handler 层抽象。
type SessionRevoker interface {
	DestroySession(token string) bool
}

// 保留 context 引用占位，避免后续在该包扩展空函数时产生未引用 import。
var _ = context.Background
