package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"
)

// SSH 拨号错误。
var (
	// ErrSSHHostKeyUnknown 表示首次连接，要求用户对返回的指纹做 TOFU 确认。
	ErrSSHHostKeyUnknown = errors.New("ssh host key unknown")
	// ErrSSHHostKeyMismatch 表示远端指纹与信任库记录不一致，可能为中间人攻击。
	ErrSSHHostKeyMismatch = errors.New("ssh host key mismatch")
	// ErrSSHHostKeyMismatchConfirmation 表示用户提交的 trust_fingerprint 与远端实际指纹不符。
	ErrSSHHostKeyMismatchConfirmation = errors.New("ssh host key confirmation mismatch")
	// ErrSSHInvalidCredential 表示传入的密码或私钥参数不合法。
	ErrSSHInvalidCredential = errors.New("invalid ssh credential")
)

// HostKeyChallenge 描述 TOFU 流程中要求用户确认的指纹信息。
type HostKeyChallenge struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	KeyType     string `json:"key_type"`
	Fingerprint string `json:"fingerprint"`
}

// SSHCredential 描述一次 SSH 登录所需的瞬时凭证。所有字段使用完毕后立即丢弃，
// 不允许被持久化、记录到日志或落盘。
type SSHCredential struct {
	// AuthType 取值 "password" 或 "private_key"。
	AuthType string
	// Secret 在 password 模式下是密码明文；private_key 模式下是 PEM 私钥明文。
	Secret string
	// Passphrase 是私钥解密口令，可为空。
	Passphrase string
}

// DialParams 是一次 SSH 拨号的输入参数。
type DialParams struct {
	Host       string
	Port       int
	Username   string
	Credential SSHCredential
	// TrustFingerprint 由前端在 TOFU 二次提交时回填，与远端实际指纹必须完全一致。
	TrustFingerprint string
	// Timeout 是 TCP 拨号超时，<=0 时使用 10s。
	Timeout time.Duration
}

// SSHDialer 负责拨号 SSH 并执行 Host Key TOFU 校验。
//
// 安全要求：
//   - 严禁使用 ssh.InsecureIgnoreHostKey()；本类型是项目内唯一允许构造 *ssh.Client 的入口。
//   - 凭证由调用方在调用前后即时提供与销毁，Dialer 不缓存任何明文凭证。
type SSHDialer struct {
	keys HostKeyStore
	now  func() time.Time
}

// NewSSHDialer 创建一个使用给定 HostKeyStore 的拨号器。
func NewSSHDialer(keys HostKeyStore) *SSHDialer {
	return &SSHDialer{keys: keys, now: time.Now}
}

// Dial 按 TOFU 三态进行拨号：
//   - 指纹已信任 → 返回 *ssh.Client；
//   - 指纹未知 → 不建立连接，返回 ErrSSHHostKeyUnknown + HostKeyChallenge；
//   - 指纹已知但不匹配 → 返回 ErrSSHHostKeyMismatch + HostKeyChallenge（用于审计与告警）。
//
// 当 params.TrustFingerprint 不为空（前端 TOFU 二次提交）：
//   - 必须与远端实际指纹完全一致，否则返回 ErrSSHHostKeyMismatchConfirmation；
//   - 校验通过后写入信任库并返回 *ssh.Client。
func (d *SSHDialer) Dial(ctx context.Context, params DialParams) (*ssh.Client, *HostKeyChallenge, error) {
	authMethod, err := buildAuthMethod(params.Credential)
	if err != nil {
		return nil, nil, err
	}
	timeout := params.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	known, knownErr := d.keys.GetHostKey(ctx, params.Host, params.Port)
	knownExists := knownErr == nil
	if knownErr != nil && !errors.Is(knownErr, ErrHostKeyNotFound) {
		return nil, nil, fmt.Errorf("lookup host key: %w", knownErr)
	}

	var (
		observedFingerprint string
		observedKeyType     string
	)
	clientConfig := &ssh.ClientConfig{
		User: params.Username,
		Auth: []ssh.AuthMethod{authMethod},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			observedKeyType = key.Type()
			observedFingerprint = sha256Fingerprint(key)
			if knownExists && known.Fingerprint != observedFingerprint {
				return ErrSSHHostKeyMismatch
			}
			return nil
		},
		Timeout: timeout,
	}

	addr := net.JoinHostPort(params.Host, strconv.Itoa(params.Port))
	client, err := dialWithContext(ctx, addr, clientConfig)
	if err != nil {
		// HostKeyCallback 返回的 mismatch 会包装在拨号错误里；优先识别它，向调用方返回告警。
		if errors.Is(err, ErrSSHHostKeyMismatch) {
			return nil, &HostKeyChallenge{
				Host:        params.Host,
				Port:        params.Port,
				KeyType:     observedKeyType,
				Fingerprint: observedFingerprint,
			}, ErrSSHHostKeyMismatch
		}
		return nil, nil, fmt.Errorf("ssh dial: %w", err)
	}

	// 拨号成功，应用 TOFU 逻辑：
	if !knownExists {
		// 首次连接路径：未携带 trust 标记则关闭连接并要求二次确认。
		if params.TrustFingerprint == "" {
			_ = client.Close()
			return nil, &HostKeyChallenge{
				Host:        params.Host,
				Port:        params.Port,
				KeyType:     observedKeyType,
				Fingerprint: observedFingerprint,
			}, ErrSSHHostKeyUnknown
		}
		if params.TrustFingerprint != observedFingerprint {
			_ = client.Close()
			return nil, &HostKeyChallenge{
				Host:        params.Host,
				Port:        params.Port,
				KeyType:     observedKeyType,
				Fingerprint: observedFingerprint,
			}, ErrSSHHostKeyMismatchConfirmation
		}
		entry := KnownHostKey{
			Host:        params.Host,
			Port:        params.Port,
			KeyType:     observedKeyType,
			Fingerprint: observedFingerprint,
			FirstSeen:   d.now().UTC(),
		}
		if err := d.keys.TrustHostKey(ctx, entry); err != nil {
			_ = client.Close()
			return nil, nil, fmt.Errorf("persist host key: %w", err)
		}
	}

	return client, nil, nil
}

func buildAuthMethod(cred SSHCredential) (ssh.AuthMethod, error) {
	switch cred.AuthType {
	case "password":
		if cred.Secret == "" {
			return nil, fmt.Errorf("%w: empty password", ErrSSHInvalidCredential)
		}
		return ssh.Password(cred.Secret), nil
	case "private_key":
		if cred.Secret == "" {
			return nil, fmt.Errorf("%w: empty private key", ErrSSHInvalidCredential)
		}
		var (
			signer ssh.Signer
			err    error
		)
		if cred.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cred.Secret), []byte(cred.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(cred.Secret))
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrSSHInvalidCredential, err)
		}
		return ssh.PublicKeys(signer), nil
	default:
		return nil, fmt.Errorf("%w: unsupported auth_type %q", ErrSSHInvalidCredential, cred.AuthType)
	}
}

func dialWithContext(ctx context.Context, addr string, config *ssh.ClientConfig) (*ssh.Client, error) {
	dialer := net.Dialer{Timeout: config.Timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	clientConn, channels, requests, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return ssh.NewClient(clientConn, channels, requests), nil
}

func sha256Fingerprint(key ssh.PublicKey) string {
	hash := sha256.Sum256(key.Marshal())
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(hash[:])
}
