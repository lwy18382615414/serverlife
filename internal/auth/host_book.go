// Package auth 提供网关会话、SSH 拨号、主机簿与 Host Key 信任库的核心类型。
//
// 安全约束：
//   - Host 结构体仅持有非敏感字段（host/port/username/备注），任何密码或私钥**不可**
//     进入持久化层；KnownHostKey 仅持有指纹，用于 TOFU 校验。
//   - 调用方在拨号/登录时由用户即时输入凭证，使用完毕即随会话销毁。
package auth

import (
	"context"
	"errors"
	"time"
)

// 主机簿相关错误。
var (
	// ErrInvalidHostInput 表示主机字段不合法。
	ErrInvalidHostInput = errors.New("invalid host input")
	// ErrHostNotFound 表示主机簿条目不存在。
	ErrHostNotFound = errors.New("host not found")
	// ErrHostAlreadyExists 表示同一 host:port + username 已经存在。
	ErrHostAlreadyExists = errors.New("host already exists")
	// ErrHostKeyNotFound 表示信任库中没有该主机的 Host Key。
	ErrHostKeyNotFound = errors.New("known host key not found")
)

// Host 是主机簿条目，登录时由用户选择并补齐凭证。
type Host struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	Username  string    `json:"username"`
	Remark    string    `json:"remark,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateHostInput 是新增主机簿条目的入参。
type CreateHostInput struct {
	Name     string
	Host     string
	Port     int
	Username string
	Remark   string
}

// UpdateHostInput 是修改主机簿条目的可变字段（指针表示是否设置）。
type UpdateHostInput struct {
	Name   *string
	Remark *string
}

// KnownHostKey 是首次连接时确认并持久化的 Host Key 指纹。
type KnownHostKey struct {
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	KeyType     string    `json:"key_type"`
	Fingerprint string    `json:"fingerprint"`
	FirstSeen   time.Time `json:"first_seen"`
}

// HostStore 是主机簿持久化接口。
type HostStore interface {
	CreateHost(ctx context.Context, input CreateHostInput) (Host, error)
	UpdateHost(ctx context.Context, id string, input UpdateHostInput) (Host, error)
	DeleteHost(ctx context.Context, id string) error
	GetHost(ctx context.Context, id string) (Host, error)
	ListHosts(ctx context.Context) ([]Host, error)
}

// HostKeyStore 是 Host Key 信任库持久化接口。
type HostKeyStore interface {
	GetHostKey(ctx context.Context, host string, port int) (KnownHostKey, error)
	TrustHostKey(ctx context.Context, entry KnownHostKey) error
	DeleteHostKey(ctx context.Context, host string, port int) error
}
