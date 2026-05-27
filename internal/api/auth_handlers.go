package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"serverlite/internal/audit"
	"serverlite/internal/auth"
)

// AuthHandler 提供登录、登出与会话信息接口。
type AuthHandler struct {
	sessions *auth.SessionManager
	dialer   *auth.SSHDialer
	local    *auth.LocalAuthenticator
	throttle *auth.LoginThrottle
	auditSvc *audit.Service
	logger   *slog.Logger
}

// AuthHandlerConfig 是 AuthHandler 的构造参数。
type AuthHandlerConfig struct {
	Sessions     *auth.SessionManager
	Dialer       *auth.SSHDialer
	Local        *auth.LocalAuthenticator
	Throttle     *auth.LoginThrottle
	AuditService *audit.Service
	Logger       *slog.Logger
}

// NewAuthHandler 创建认证 API handler。
func NewAuthHandler(config AuthHandlerConfig) *AuthHandler {
	logger := config.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthHandler{
		sessions: config.Sessions,
		dialer:   config.Dialer,
		local:    config.Local,
		throttle: config.Throttle,
		auditSvc: config.AuditService,
		logger:   logger,
	}
}

type loginRequest struct {
	IsLocal          bool   `json:"is_local"`
	GatewayPassword  string `json:"gateway_password,omitempty"`
	Host             string `json:"host,omitempty"`
	Port             int    `json:"port,omitempty"`
	Username         string `json:"username,omitempty"`
	AuthType         string `json:"auth_type,omitempty"`
	Credential       string `json:"credential,omitempty"`
	Passphrase       string `json:"passphrase,omitempty"`
	TrustFingerprint string `json:"trust_fingerprint,omitempty"`
}

type loginResponse struct {
	Session loginSessionView `json:"session"`
}

type loginSessionView struct {
	HostInfo  string    `json:"host_info"`
	IsLocal   bool      `json:"is_local"`
	ExpiresAt time.Time `json:"expires_at"`
}

type hostKeyChallengeView struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	KeyType     string `json:"key_type"`
	Fingerprint string `json:"fingerprint"`
}

// Login 处理 POST /auth/login，支持远程 SSH 与本地两种登录载荷。
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if err := decodeJSON(w, r, &request); err != nil {
		WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", "请求 JSON 不合法", nil)
		return
	}
	remoteAddr, userAgent := requestAudit(r)
	ipKey := "ip:" + clientIP(r)

	if !h.allowOrReject(w, r, ipKey, "", remoteAddr, userAgent) {
		return
	}

	if request.IsLocal {
		h.handleLocalLogin(w, r, request, ipKey, remoteAddr, userAgent)
		return
	}
	h.handleRemoteLogin(w, r, request, ipKey, remoteAddr, userAgent)
}

func (h *AuthHandler) handleLocalLogin(w http.ResponseWriter, r *http.Request, request loginRequest, ipKey, remoteAddr, userAgent string) {
	localKey := "local"
	if !h.allowOrReject(w, r, localKey, "", remoteAddr, userAgent) {
		return
	}
	if h.local == nil || !h.local.Enabled() {
		h.throttle.RegisterFailure(ipKey)
		h.throttle.RegisterFailure(localKey)
		h.recordLoginFailure(r.Context(), "local", "local_mode_disabled", remoteAddr, userAgent)
		WriteError(w, r, http.StatusForbidden, "LOCAL_MODE_DISABLED", "本地管理模式未启用，请联系管理员配置 SERVERLITE_ADMIN_PASSWORD", nil)
		return
	}
	if err := h.local.Verify(request.GatewayPassword); err != nil {
		h.throttle.RegisterFailure(ipKey)
		h.throttle.RegisterFailure(localKey)
		h.recordLoginFailure(r.Context(), "local", "invalid_local_password", remoteAddr, userAgent)
		WriteError(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", "用户名或密码错误", nil)
		return
	}
	session, err := h.sessions.CreateSession(nil, "Local Host", true, remoteAddr)
	if err != nil {
		h.recordLoginFailure(r.Context(), "local", "session_create_failed", remoteAddr, userAgent)
		WriteError(w, r, http.StatusInternalServerError, "LOGIN_FAILED", "登录失败", nil)
		return
	}
	h.throttle.RegisterSuccess(ipKey)
	h.throttle.RegisterSuccess(localKey)
	h.writeLoginSuccess(w, r, session, "local", remoteAddr, userAgent)
}

func (h *AuthHandler) handleRemoteLogin(w http.ResponseWriter, r *http.Request, request loginRequest, ipKey, remoteAddr, userAgent string) {
	host, port, username, err := auth.ValidateRemoteHostInput(request.Host, request.Port, request.Username)
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "主机、端口或用户名不合法", nil)
		return
	}
	targetKey := fmt.Sprintf("host:%s:%d:%s", host, port, username)
	if !h.allowOrReject(w, r, targetKey, fmt.Sprintf("%s@%s:%d", username, host, port), remoteAddr, userAgent) {
		return
	}

	dialCtx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	client, challenge, err := h.dialer.Dial(dialCtx, auth.DialParams{
		Host:             host,
		Port:             port,
		Username:         username,
		Credential:       auth.SSHCredential{AuthType: request.AuthType, Secret: request.Credential, Passphrase: request.Passphrase},
		TrustFingerprint: request.TrustFingerprint,
	})
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrSSHHostKeyUnknown):
			// 未知指纹：不计为失败，提示前端做 TOFU 确认。
			WriteError(w, r, http.StatusConflict, "HOST_KEY_CHALLENGE", "首次连接，请确认主机指纹", map[string]any{
				"host_key_challenge": hostKeyChallengeView{
					Host:        challenge.Host,
					Port:        challenge.Port,
					KeyType:     challenge.KeyType,
					Fingerprint: challenge.Fingerprint,
				},
			})
			return
		case errors.Is(err, auth.ErrSSHHostKeyMismatch):
			h.throttle.RegisterFailure(ipKey)
			h.throttle.RegisterFailure(targetKey)
			h.recordHostKeyMismatch(r.Context(), challenge, remoteAddr, userAgent)
			WriteError(w, r, http.StatusUnauthorized, "HOST_KEY_MISMATCH", "远端 Host Key 指纹与已记录的不一致，可能存在中间人攻击", map[string]any{
				"observed_fingerprint": challenge.Fingerprint,
			})
			return
		case errors.Is(err, auth.ErrSSHHostKeyMismatchConfirmation):
			h.throttle.RegisterFailure(ipKey)
			h.throttle.RegisterFailure(targetKey)
			h.recordLoginFailure(r.Context(), fmt.Sprintf("%s@%s:%d", username, host, port), "trust_fingerprint_mismatch", remoteAddr, userAgent)
			WriteError(w, r, http.StatusBadRequest, "INVALID_ARGUMENT", "提交的 trust_fingerprint 与远端指纹不一致，请重新确认", nil)
			return
		case errors.Is(err, auth.ErrSSHInvalidCredential):
			h.throttle.RegisterFailure(ipKey)
			h.throttle.RegisterFailure(targetKey)
			h.recordLoginFailure(r.Context(), fmt.Sprintf("%s@%s:%d", username, host, port), "invalid_credential", remoteAddr, userAgent)
			WriteError(w, r, http.StatusBadRequest, "INVALID_CREDENTIAL", "认证信息不合法（密码或私钥）", nil)
			return
		default:
			h.throttle.RegisterFailure(ipKey)
			h.throttle.RegisterFailure(targetKey)
			h.recordLoginFailure(r.Context(), fmt.Sprintf("%s@%s:%d", username, host, port), "ssh_dial_failed", remoteAddr, userAgent)
			WriteError(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", "SSH 登录失败：请检查主机、用户名或凭证", nil)
			return
		}
	}

	hostInfo := auth.FormatHostInfo(username, host, port)
	session, err := h.sessions.CreateSession(client, hostInfo, false, remoteAddr)
	if err != nil {
		_ = client.Close()
		h.recordLoginFailure(r.Context(), hostInfo, "session_create_failed", remoteAddr, userAgent)
		WriteError(w, r, http.StatusInternalServerError, "LOGIN_FAILED", "登录失败", nil)
		return
	}
	// 首次连接成功表示 TOFU 信任已经写入，单独记一条审计，方便追溯。
	if request.TrustFingerprint != "" {
		h.recordHostKeyTrust(r.Context(), host, port, request.TrustFingerprint, remoteAddr, userAgent)
	}
	h.throttle.RegisterSuccess(ipKey)
	h.throttle.RegisterSuccess(targetKey)
	h.writeLoginSuccess(w, r, session, hostInfo, remoteAddr, userAgent)
}

// Logout 处理 POST /auth/logout。
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	subject, ok := AuthSubjectFromContext(r.Context())
	if ok {
		token := subject.Session.Token
		hostInfo := subject.Session.HostInfo
		h.sessions.DestroySession(token)
		remoteAddr, userAgent := requestAudit(r)
		recordAuditEvent(r.Context(), h.auditSvc, h.logger, audit.AppendInput{
			Action:     audit.ActionAuthLogout,
			Result:     audit.ResultSuccess,
			TargetType: "session",
			TargetID:   auth.HashSessionToken(token),
			Metadata:   map[string]any{"host_info": hostInfo},
			RemoteAddr: remoteAddr,
			UserAgent:  userAgent,
		})
	}
	setSessionCookie(w, "", -1, time.Unix(0, 0).UTC().Format(http.TimeFormat))
	setCSRFCookie(w, "", -1, time.Unix(0, 0).UTC().Format(http.TimeFormat))
	WriteData(w, r, http.StatusOK, map[string]bool{"logged_out": true})
}

// Me 返回当前登录会话信息。
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	subject, ok := AuthSubjectFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录", nil)
		return
	}
	WriteData(w, r, http.StatusOK, loginSessionView{
		HostInfo:  subject.Session.HostInfo,
		IsLocal:   subject.Session.IsLocal,
		ExpiresAt: subject.Session.ExpiresAt,
	})
}

// LocalModeStatus 处理 GET /auth/local-status，告诉前端本地 Tab 是否可用。
func (h *AuthHandler) LocalModeStatus(w http.ResponseWriter, r *http.Request) {
	enabled := h.local != nil && h.local.Enabled()
	WriteData(w, r, http.StatusOK, map[string]bool{"enabled": enabled})
}

func (h *AuthHandler) writeLoginSuccess(w http.ResponseWriter, r *http.Request, session *auth.Session, hostInfo, remoteAddr, userAgent string) {
	maxAge := int(time.Until(session.ExpiresAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	expiresHTTP := session.ExpiresAt.Format(http.TimeFormat)
	setSessionCookie(w, session.Token, maxAge, expiresHTTP)
	setCSRFCookie(w, session.CSRFToken, maxAge, expiresHTTP)
	recordAuditEvent(r.Context(), h.auditSvc, h.logger, audit.AppendInput{
		Action:     audit.ActionAuthLogin,
		Result:     audit.ResultSuccess,
		TargetType: "session",
		TargetID:   auth.HashSessionToken(session.Token),
		Metadata:   map[string]any{"host_info": hostInfo, "is_local": session.IsLocal},
		RemoteAddr: remoteAddr,
		UserAgent:  userAgent,
	})
	WriteData(w, r, http.StatusOK, loginResponse{
		Session: loginSessionView{
			HostInfo:  session.HostInfo,
			IsLocal:   session.IsLocal,
			ExpiresAt: session.ExpiresAt,
		},
	})
}

func (h *AuthHandler) allowOrReject(w http.ResponseWriter, r *http.Request, key string, hostInfo string, remoteAddr, userAgent string) bool {
	allowed, retryAfter := h.throttle.Allow(key)
	if allowed {
		return true
	}
	seconds := int(retryAfter.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	recordAuditEvent(r.Context(), h.auditSvc, h.logger, audit.AppendInput{
		Action:     audit.ActionAuthThrottled,
		Result:     audit.ResultFailure,
		TargetType: "login",
		Metadata:   map[string]any{"key": key, "retry_after_seconds": seconds, "host_info": hostInfo},
		RemoteAddr: remoteAddr,
		UserAgent:  userAgent,
	})
	WriteError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "登录尝试过于频繁，请稍后再试", map[string]int{"retry_after_seconds": seconds})
	return false
}

func (h *AuthHandler) recordLoginFailure(ctx context.Context, hostInfo, reason, remoteAddr, userAgent string) {
	recordAuditEvent(ctx, h.auditSvc, h.logger, audit.AppendInput{
		Action:     audit.ActionAuthLogin,
		Result:     audit.ResultFailure,
		TargetType: "session",
		Metadata:   map[string]any{"reason": reason, "host_info": hostInfo},
		RemoteAddr: remoteAddr,
		UserAgent:  userAgent,
	})
}

func (h *AuthHandler) recordHostKeyMismatch(ctx context.Context, challenge *auth.HostKeyChallenge, remoteAddr, userAgent string) {
	metadata := map[string]any{}
	if challenge != nil {
		metadata["host"] = challenge.Host
		metadata["port"] = challenge.Port
		metadata["key_type"] = challenge.KeyType
		metadata["observed_fingerprint"] = challenge.Fingerprint
	}
	recordAuditEvent(ctx, h.auditSvc, h.logger, audit.AppendInput{
		Action:     audit.ActionHostKeyMismatch,
		Result:     audit.ResultFailure,
		TargetType: "host_key",
		Metadata:   metadata,
		RemoteAddr: remoteAddr,
		UserAgent:  userAgent,
	})
}

func (h *AuthHandler) recordHostKeyTrust(ctx context.Context, host string, port int, fingerprint, remoteAddr, userAgent string) {
	recordAuditEvent(ctx, h.auditSvc, h.logger, audit.AppendInput{
		Action:     audit.ActionHostKeyTrust,
		Result:     audit.ResultSuccess,
		TargetType: "host_key",
		Metadata:   map[string]any{"host": host, "port": port, "fingerprint": fingerprint},
		RemoteAddr: remoteAddr,
		UserAgent:  userAgent,
	})
}

func clientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	addr := r.RemoteAddr
	if idx := strings.LastIndex(addr, ":"); idx > 0 {
		return addr[:idx]
	}
	return addr
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	reader := http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("request body must contain a single JSON value")
	}
	return nil
}
