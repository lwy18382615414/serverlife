// Package sshctx 在 context.Context 中传递当前会话的 SSH 客户端，
// 使下游服务层（systemd / docker / nginx）能在远程模式下复用同一连接，
// 而无需关心是否处于本地模式（Dual Mode）。
package sshctx

import (
	"context"

	"golang.org/x/crypto/ssh"
)

type clientKey struct{}
type hostInfoKey struct{}

// WithClient 把 *ssh.Client 注入到 ctx；client 为 nil 时直接返回原 ctx。
func WithClient(ctx context.Context, client *ssh.Client) context.Context {
	if client == nil {
		return ctx
	}
	return context.WithValue(ctx, clientKey{}, client)
}

// ClientFromContext 从 ctx 取出 *ssh.Client；本地模式下返回 (nil, false)。
func ClientFromContext(ctx context.Context) (*ssh.Client, bool) {
	if ctx == nil {
		return nil, false
	}
	client, ok := ctx.Value(clientKey{}).(*ssh.Client)
	if !ok || client == nil {
		return nil, false
	}
	return client, true
}

// WithHostInfo 注入展示用的主机标识，供下游审计/错误日志使用。
func WithHostInfo(ctx context.Context, hostInfo string) context.Context {
	if hostInfo == "" {
		return ctx
	}
	return context.WithValue(ctx, hostInfoKey{}, hostInfo)
}

// HostInfoFromContext 取出展示用的主机标识；缺省返回空字符串。
func HostInfoFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if value, ok := ctx.Value(hostInfoKey{}).(string); ok {
		return value
	}
	return ""
}
