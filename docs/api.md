# ServerLite API 文档

> 本文件由 `go run ./cmd/api-docs` 生成。新增后端 API 时，请先补 `internal/api.RouteDocs()` 元数据，再由 hook 自动刷新本文档。

## 通用约定

- API 前缀：`/api/v1`
- 成功响应：`{ "data": ... }`
- 错误响应：`{ "error": { "code", "message", "details" } }`
- 认证方式：浏览器优先使用 `serverlite_session` HttpOnly cookie；API/CLI 可使用 `Authorization: Bearer <token>`。
- CSRF：使用 cookie 认证的 `POST` / `PUT` / `PATCH` / `DELETE` 请求需要把 `serverlite_csrf` cookie 值作为 `X-CSRF-Token` header 传回；Bearer token 认证不需要。
- 交互式文档：`/api/v1/swagger`；OpenAPI JSON：`/api/v1/openapi.json`。
- 文档更新：提交前 hook 会自动运行 `go run ./cmd/api-docs` 并刷新本文档。

## 接口列表

| Method | Path | 说明 | 认证 |
|---|---|---|---|
| `GET` | `/api/v1/health` | 健康检查，确认服务进程存活。 | 无需认证 |
| `GET` | `/api/v1/openapi.json` | 返回 OpenAPI 3.0 JSON 文档。 | 无需认证 |
| `GET` | `/api/v1/swagger` | 打开 Swagger UI 交互式接口文档。 | 无需认证 |
| `GET` | `/api/v1/auth/local-status` | 查询本地管理模式是否启用（SERVERLITE_ADMIN_PASSWORD 是否已配置）。 | 无需认证 |
| `POST` | `/api/v1/auth/login` | 使用 SSH 凭证或本地网关密码登录。 | 无需认证 |
| `POST` | `/api/v1/auth/logout` | 撤销当前会话并关闭底层 SSH 连接。 | 需要登录 |
| `GET` | `/api/v1/auth/me` | 返回当前会话主机信息与过期时间。 | 需要登录 |
| `GET` | `/api/v1/hosts` | 返回主机簿条目列表（仅非敏感字段，不含密码或私钥）。 | 需要登录 |
| `POST` | `/api/v1/hosts` | 新增一条主机簿条目。 | 需要登录 |
| `PATCH` | `/api/v1/hosts/{id}` | 修改主机簿条目的 name 或 remark。 | 需要登录 |
| `DELETE` | `/api/v1/hosts/{id}` | 删除主机簿条目，需要 ?confirm={id} 查询参数。 | 需要登录 |
| `GET` | `/api/v1/audit/events` | 按时间倒序返回审计事件。 | 需要登录 |
| `GET` | `/api/v1/services` | 返回 systemd service 单元概要列表。 | 需要登录 |
| `GET` | `/api/v1/services/{name}` | 返回 systemd 单元详情。 | 需要登录 |
| `GET` | `/api/v1/docker/containers` | 返回 Docker 容器概要列表（远程会话通过 SSH 拨号到远端 docker.sock）。 | 需要登录 |
| `GET` | `/api/v1/docker/containers/{id}` | 返回指定 Docker 容器的详细信息。 | 需要登录 |
| `GET` | `/api/v1/docker/containers/{id}/logs` | 返回指定 Docker 容器的最新日志。 | 需要登录 |
| `GET` | `/api/v1/nginx/sites` | 返回 Nginx 虚拟主机站点概要列表。 | 需要登录 |
| `GET` | `/api/v1/nginx/sites/{filename}/config` | 返回指定 Nginx 站点配置文件内容。 | 需要登录 |

## `GET /api/v1/health`

健康检查，确认服务进程存活。

- 认证：无需认证
- 成功状态码：`200`
- 常见错误：`500 INTERNAL_ERROR`

## `GET /api/v1/openapi.json`

返回 OpenAPI 3.0 JSON 文档。

- 认证：无需认证
- 成功状态码：`200`

## `GET /api/v1/swagger`

打开 Swagger UI 交互式接口文档。

- 认证：无需认证
- 成功状态码：`200`

## `GET /api/v1/auth/local-status`

查询本地管理模式是否启用（SERVERLITE_ADMIN_PASSWORD 是否已配置）。

- 认证：无需认证
- 成功状态码：`200`

## `POST /api/v1/auth/login`

使用 SSH 凭证或本地网关密码登录。

- 认证：无需认证
- 请求：JSON body
- 成功状态码：`200`
- 常见错误：`400 INVALID_JSON / INVALID_ARGUMENT / INVALID_CREDENTIAL`、`401 INVALID_CREDENTIALS / HOST_KEY_MISMATCH`、`403 LOCAL_MODE_DISABLED`、`409 HOST_KEY_CHALLENGE（首次连接 TOFU）`、`429 RATE_LIMITED`、`500 LOGIN_FAILED`
- 备注：
  - 远程模式字段：host / port / username / auth_type(password|private_key) / credential / passphrase。
  - 本地模式字段：is_local=true / gateway_password。
  - 首次连接远程主机返回 409 + host_key_challenge，前端确认指纹后须二次提交 trust_fingerprint。
  - 响应不返回 session token；后端写 `serverlite_session`（HttpOnly）与 `serverlite_csrf` 两个 Cookie。

## `POST /api/v1/auth/logout`

撤销当前会话并关闭底层 SSH 连接。

- 认证：需要登录
- 成功状态码：`200`
- 常见错误：`401 UNAUTHENTICATED`、`403 CSRF_REQUIRED`

## `GET /api/v1/auth/me`

返回当前会话主机信息与过期时间。

- 认证：需要登录
- 成功状态码：`200`
- 常见错误：`401 UNAUTHENTICATED`

## `GET /api/v1/hosts`

返回主机簿条目列表（仅非敏感字段，不含密码或私钥）。

- 认证：需要登录
- 成功状态码：`200`
- 常见错误：`401 UNAUTHENTICATED`

## `POST /api/v1/hosts`

新增一条主机簿条目。

- 认证：需要登录
- 请求：JSON body
- 成功状态码：`201`
- 常见错误：`400 INVALID_ARGUMENT`、`401 UNAUTHENTICATED`、`403 CSRF_REQUIRED`、`409 HOST_ALREADY_EXISTS`

## `PATCH /api/v1/hosts/{id}`

修改主机簿条目的 name 或 remark。

- 认证：需要登录
- 请求：JSON body
- 成功状态码：`200`
- 常见错误：`400 INVALID_ARGUMENT`、`401 UNAUTHENTICATED`、`403 CSRF_REQUIRED`、`404 HOST_NOT_FOUND`

## `DELETE /api/v1/hosts/{id}`

删除主机簿条目，需要 ?confirm={id} 查询参数。

- 认证：需要登录
- 成功状态码：`204`
- 常见错误：`401 UNAUTHENTICATED`、`403 CSRF_REQUIRED`、`404 HOST_NOT_FOUND`、`412 CONFIRM_REQUIRED`

## `GET /api/v1/audit/events`

按时间倒序返回审计事件。

- 认证：需要登录
- 成功状态码：`200`
- 常见错误：`400 INVALID_ARGUMENT`、`401 UNAUTHENTICATED`

## `GET /api/v1/services`

返回 systemd service 单元概要列表。

- 认证：需要登录
- 成功状态码：`200`
- 备注：
  - Dual Mode：远程会话通过 SSH 在远端执行 `systemctl`；本地会话使用本地 systemctl。

## `GET /api/v1/services/{name}`

返回 systemd 单元详情。

- 认证：需要登录
- 成功状态码：`200`

## `GET /api/v1/docker/containers`

返回 Docker 容器概要列表（远程会话通过 SSH 拨号到远端 docker.sock）。

- 认证：需要登录
- 成功状态码：`200`
- 常见错误：`403 DOCKER_PERMISSION_DENIED`

## `GET /api/v1/docker/containers/{id}`

返回指定 Docker 容器的详细信息。

- 认证：需要登录
- 成功状态码：`200`

## `GET /api/v1/docker/containers/{id}/logs`

返回指定 Docker 容器的最新日志。

- 认证：需要登录
- 成功状态码：`200`

## `GET /api/v1/nginx/sites`

返回 Nginx 虚拟主机站点概要列表。

- 认证：需要登录
- 成功状态码：`200`

## `GET /api/v1/nginx/sites/{filename}/config`

返回指定 Nginx 站点配置文件内容。

- 认证：需要登录
- 成功状态码：`200`

