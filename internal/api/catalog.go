package api

// RouteDoc 描述一个公开 HTTP API，用于生成接口文档。
type RouteDoc struct {
	Method      string
	Path        string
	Summary     string
	Auth        string
	Request     string
	Success     string
	Errors      []string
	Notes       []string
	RequestBody string
	Response    string
}

// RouteDocs 返回 `/api/v1` 下的接口文档元数据。
func RouteDocs() []RouteDoc {
	return []RouteDoc{
		{
			Method:  "GET",
			Path:    "/health",
			Summary: "健康检查，确认服务进程存活。",
			Auth:    "无需认证",
			Success: "200",
			Errors:  []string{"500 INTERNAL_ERROR"},
		},
		{
			Method:  "GET",
			Path:    "/openapi.json",
			Summary: "返回 OpenAPI 3.0 JSON 文档。",
			Auth:    "无需认证",
			Success: "200",
		},
		{
			Method:  "GET",
			Path:    "/swagger",
			Summary: "打开 Swagger UI 交互式接口文档。",
			Auth:    "无需认证",
			Success: "200",
		},
		{
			Method:  "GET",
			Path:    "/auth/local-status",
			Summary: "查询本地管理模式是否启用（SERVERLITE_ADMIN_PASSWORD 是否已配置）。",
			Auth:    "无需认证",
			Success: "200",
		},
		{
			Method:  "POST",
			Path:    "/auth/login",
			Summary: "使用 SSH 凭证或本地网关密码登录。",
			Auth:    "无需认证",
			Request: "JSON body",
			Success: "200",
			Errors: []string{
				"400 INVALID_JSON / INVALID_ARGUMENT / INVALID_CREDENTIAL",
				"401 INVALID_CREDENTIALS / HOST_KEY_MISMATCH",
				"403 LOCAL_MODE_DISABLED",
				"409 HOST_KEY_CHALLENGE（首次连接 TOFU）",
				"429 RATE_LIMITED",
				"500 LOGIN_FAILED",
			},
			Notes: []string{
				"远程模式字段：host / port / username / auth_type(password|private_key) / credential / passphrase。",
				"本地模式字段：is_local=true / gateway_password。",
				"首次连接远程主机返回 409 + host_key_challenge，前端确认指纹后须二次提交 trust_fingerprint。",
				"响应不返回 session token；后端写 `serverlite_session`（HttpOnly）与 `serverlite_csrf` 两个 Cookie。",
			},
		},
		{
			Method:  "POST",
			Path:    "/auth/logout",
			Summary: "撤销当前会话并关闭底层 SSH 连接。",
			Auth:    "需要登录",
			Success: "200",
			Errors:  []string{"401 UNAUTHENTICATED", "403 CSRF_REQUIRED"},
		},
		{
			Method:  "GET",
			Path:    "/auth/me",
			Summary: "返回当前会话主机信息与过期时间。",
			Auth:    "需要登录",
			Success: "200",
			Errors:  []string{"401 UNAUTHENTICATED"},
		},
		{
			Method:  "GET",
			Path:    "/hosts",
			Summary: "返回主机簿条目列表（仅非敏感字段，不含密码或私钥）。",
			Auth:    "需要登录",
			Success: "200",
			Errors:  []string{"401 UNAUTHENTICATED"},
		},
		{
			Method:  "POST",
			Path:    "/hosts",
			Summary: "新增一条主机簿条目。",
			Auth:    "需要登录",
			Request: "JSON body",
			Success: "201",
			Errors:  []string{"400 INVALID_ARGUMENT", "401 UNAUTHENTICATED", "403 CSRF_REQUIRED", "409 HOST_ALREADY_EXISTS"},
		},
		{
			Method:  "PATCH",
			Path:    "/hosts/{id}",
			Summary: "修改主机簿条目的 name 或 remark。",
			Auth:    "需要登录",
			Request: "JSON body",
			Success: "200",
			Errors:  []string{"400 INVALID_ARGUMENT", "401 UNAUTHENTICATED", "403 CSRF_REQUIRED", "404 HOST_NOT_FOUND"},
		},
		{
			Method:  "DELETE",
			Path:    "/hosts/{id}",
			Summary: "删除主机簿条目，需要 ?confirm={id} 查询参数。",
			Auth:    "需要登录",
			Success: "204",
			Errors:  []string{"401 UNAUTHENTICATED", "403 CSRF_REQUIRED", "404 HOST_NOT_FOUND", "412 CONFIRM_REQUIRED"},
		},
		{
			Method:  "GET",
			Path:    "/audit/events",
			Summary: "按时间倒序返回审计事件。",
			Auth:    "需要登录",
			Success: "200",
			Errors:  []string{"400 INVALID_ARGUMENT", "401 UNAUTHENTICATED"},
		},
		{
			Method:  "GET",
			Path:    "/services",
			Summary: "返回 systemd service 单元概要列表。",
			Auth:    "需要登录",
			Success: "200",
			Notes: []string{
				"Dual Mode：远程会话通过 SSH 在远端执行 `systemctl`；本地会话使用本地 systemctl。",
			},
		},
		{
			Method:  "GET",
			Path:    "/services/{name}",
			Summary: "返回 systemd 单元详情。",
			Auth:    "需要登录",
			Success: "200",
		},
		{
			Method:  "GET",
			Path:    "/docker/containers",
			Summary: "返回 Docker 容器概要列表（远程会话通过 SSH 拨号到远端 docker.sock）。",
			Auth:    "需要登录",
			Success: "200",
			Errors:  []string{"403 DOCKER_PERMISSION_DENIED"},
		},
		{
			Method:  "GET",
			Path:    "/docker/containers/{id}",
			Summary: "返回指定 Docker 容器的详细信息。",
			Auth:    "需要登录",
			Success: "200",
		},
		{
			Method:  "GET",
			Path:    "/docker/containers/{id}/logs",
			Summary: "返回指定 Docker 容器的最新日志。",
			Auth:    "需要登录",
			Success: "200",
		},
		{
			Method:  "GET",
			Path:    "/nginx/sites",
			Summary: "返回 Nginx 虚拟主机站点概要列表。",
			Auth:    "需要登录",
			Success: "200",
		},
		{
			Method:  "GET",
			Path:    "/nginx/sites/{filename}/config",
			Summary: "返回指定 Nginx 站点配置文件内容。",
			Auth:    "需要登录",
			Success: "200",
		},
	}
}
