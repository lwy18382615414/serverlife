# ServerLite 架构重构：完全无状态的 SSH 登录网关

经过与用户的交互式对齐，我们确定了 ServerLite 架构重构的具体实现细节。ServerLite 将由单机本地部署面板升级为**完全无状态的 SSH 登录网关**。

在此模式下，网关的 SQLite 数据库中**完全不存储**受控服务器的任何密码或私钥，消除了敏感凭证泄露的风险。用户在网页首屏直接通过 SSH 凭证登录。登录成功后，网关在内存中维护该会话绑定的 SSH 客户端连接。当会话结束或超时，连接即被关闭。同时提供"本地主机"管理选项，通过环境变量密码进行保护。

为兼顾可用性与"零凭证持久化"原则，引入仅保存非敏感字段（主机名、端口、用户名、备注、Host Key 指纹）的**主机簿（Host Book）**，凭证仍每次登录时由用户手工输入。

---

## 敏感设计与安全防线

> [!IMPORTANT]
> - **无凭证持久化**：SQLite 数据库只用于记录审计日志（`audit_events`）、主机簿（`hosts`）与已信任的 Host Key 指纹（`known_host_keys`）；密码、私钥、私钥口令一律不入库、不落盘、不写日志。
> - **主控密钥消除**：由于不再保存加密凭证，免去了配置 `SERVERLITE_ENCRYPTION_KEY` 的要求。
> - **本地管理访问保护**：管理"本地主机"（直接以网关进程权限执行本地命令）不需要配置 SSH 证书，但在登录时必须输入网关主密码（由环境变量 `SERVERLITE_ADMIN_PASSWORD` 预设，若未设置则禁用本地管理模式），防止未授权的网页访问者控制网关宿主机。
> - **会话绑定连接**：所有 SSH 连接均为内存中 Session 独占，会话注销（Logout）或后端重启时，SSH 物理连接会立即安全关闭。
> - **强制 HTTPS**：监听地址非 loopback（即 `127.0.0.1` / `::1` 之外）时，必须启用 TLS，否则启动直接失败；可通过 `SERVERLITE_ALLOW_PLAINTEXT=1` 显式 opt-out（中文释义：明文降级开关，仅限本地实验）。理由：登录表单要求用户上传 SSH 密码/私钥明文，链路一旦被嗅探则零凭证持久化的安全收益完全失效。
> - **SSH Host Key 校验（TOFU，Trust On First Use，中文释义：首次使用即信任）**：首次连接某主机时，网关将远端 Host Key 指纹返回前端要求用户人工确认；确认后写入 `known_host_keys` 表。后续登录强制比对，指纹变化即拒绝连接并提示可能的中间人攻击。严禁使用 `ssh.InsecureIgnoreHostKey`。
> - **登录滥用防护**：`Login` 端点对源 IP 与目标 `host:port` 做双维度限流与失败计数，连续失败采用指数退避；同样适用于本地模式的 `gateway_password` 校验，避免网关变成对外的 SSH 爆破跳板或在线撞库点。
> - **Cookie 与 CSRF**：Session Cookie 必须 `HttpOnly; Secure; SameSite=Strict; Path=/`；所有 state-changing（中文释义：会修改状态的）请求（POST/PUT/PATCH/DELETE）必须携带 `X-CSRF-Token` 头，与 Session 绑定的随机 Token 比对一致。
> - **审计可追溯**：审计日志记录"会话来源 IP + 目标主机标识 + 操作动作"，不记录任何凭证或私钥指纹原文。

---

## 架构逻辑与依赖流

下面是无状态 SSH 会话的工作流：

```mermaid
graph TD
    Client[Web 浏览器] -->|1. 提交 SSH 凭证或本地主密码 + CSRF| LoginHandler[登录处理器]
    LoginHandler -->|2. 限流与失败计数校验| RateLimiter[登录限流器]
    RateLimiter -->|3a. 远程: 拨号 SSH + Host Key 校验| SSHFactory[SSH 客户端工厂]
    SSHFactory -->|3a-1. 指纹未知, 返回待确认| Client
    SSHFactory -->|3a-2. 指纹已信任或用户确认| RemoteHost[受控 Linux 服务器]
    LoginHandler -->|3b. 本地: 验证 SERVERLITE_ADMIN_PASSWORD| LocalCheck{密码是否正确?}
    RemoteHost -->|4a. 建立连接| SessionManager[内存 Session 管理器]
    LocalCheck -->|4b. 验证通过| SessionManager
    SessionManager -->|5. 生成会话 Token + CSRF Token, 写入 Cookie| Client
    Client -->|6. 后续请求携带 Cookie + X-CSRF-Token| ApiGateway[ServerLite HTTP 网关]
    ApiGateway -->|7. 提取并校验 Session + CSRF| AuthMiddleware[会话鉴权中间件]
    AuthMiddleware -->|8. 从 SessionManager 取 SSH Client| Service[Docker/Systemd/Nginx 业务层]
    Service -->|9. 执行逻辑| Execution{上下文是否含 SSH Client?}
    Execution -->|有| RemoteRun[通过 SSH 执行远程命令/拨号远程 Docker Socket/SFTP 写文件]
    Execution -->|无| LocalRun[在网关本地执行命令/拨号本地 Docker Socket]
```

---

## 提议的变更列表

### 1. 内存会话管理层 (`internal/auth`)

#### [MODIFY] [service.go](file:///D:/code/ServerLite/internal/auth/service.go) / [session.go](file:///D:/code/ServerLite/internal/auth/session.go)
- 废弃基于 SQLite 的 `auth_users` 和 `auth_sessions` 验证逻辑。
- 实现一个内存中的会话管理器 `SessionManager`：
  - 维护结构 `map[string]*Session`（使用读写锁保护）。
  - `Session` 结构体包含：
    - `Token`：会话随机 Token（≥ 32 字节 `crypto/rand`）。
    - `CSRFToken`：与会话绑定的 CSRF Token（≥ 32 字节 `crypto/rand`）。
    - `IsLocal`：布尔值，是否为本地管理模式。
    - `SSHClient`：远程模式下的 `*ssh.Client` 连接实例。
    - `HostInfo`：展示用的主机标识（如 `root@192.168.1.100:22`）。
    - `RemoteAddr`：登录来源 IP（用于审计）。
    - `ExpiresAt`：会话过期时间（默认 24 小时，可配 `SERVERLITE_SESSION_TTL`）。
  - 提供 `CreateSession(sshClient *ssh.Client, hostInfo string, isLocal bool, remoteAddr string, ttl time.Duration) *Session`（内部生成 Token 与 CSRF Token）。
  - 提供 `GetSession(token string) (*Session, bool)`
  - 提供 `DestroySession(token string)`：**必须在销毁时安全关闭底层 `SSHClient`**。
  - 启动定时协程定期清理并关闭已过期的 Session 及其对应的 SSH 连接；进程退出（`signal.NotifyContext` 捕获 SIGINT/SIGTERM）时统一 `Close()` 全部 Session。

---

### 2. 主机簿与 Host Key 信任库（新增持久化层，仅非敏感字段）

#### [NEW] `internal/store/sqlite/host_store.go` + 迁移脚本
新增两张表，**严禁存放任何密码、私钥、口令**：

```sql
CREATE TABLE hosts (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    host        TEXT NOT NULL,
    port        INTEGER NOT NULL DEFAULT 22,
    username    TEXT NOT NULL,
    remark      TEXT,
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL,
    UNIQUE (host, port, username)
);

CREATE TABLE known_host_keys (
    host        TEXT NOT NULL,
    port        INTEGER NOT NULL,
    key_type    TEXT NOT NULL,         -- ssh-rsa / ssh-ed25519 / ecdsa-sha2-...
    fingerprint TEXT NOT NULL,         -- SHA256:base64
    first_seen  DATETIME NOT NULL,
    PRIMARY KEY (host, port)
);
```

#### [NEW] `internal/api/hosts.go`
- `GET  /api/v1/hosts` 列出主机簿条目。
- `POST /api/v1/hosts` 新增条目（请求体只含 name/host/port/username/remark）。
- `PATCH /api/v1/hosts/{id}` 修改备注/名称。
- `DELETE /api/v1/hosts/{id}?confirm={id}` 删除。
- 登录页可从主机簿选择条目预填，凭证字段仍要求用户手工输入；后端在 `Login` 时**不读取**主机簿的密码字段（因为根本不存）。

---

### 3. SSH 客户端工厂与 Host Key TOFU 流程

#### [NEW] `internal/auth/ssh_dialer.go`
- 提供 `Dial(ctx, params DialParams) (*ssh.Client, *HostKeyChallenge, error)`：
  - `HostKeyCallback` 实现：
    1. 查 `known_host_keys`，若不存在 → 不建立连接，返回 `HostKeyChallenge{Fingerprint, KeyType}` 给 Handler 用于前端二次确认；
    2. 若存在且指纹一致 → 放行；
    3. 若存在但指纹不一致 → 立即返回 `ErrHostKeyMismatch`，登录失败并审计告警。
  - 严禁使用 `ssh.InsecureIgnoreHostKey`，代码中加 `golangci-lint` 自定义 forbid 规则兜底。
- `Login` Handler 协作：
  - 若返回 `HostKeyChallenge`，响应 `409 Conflict` + payload `{ "host_key_challenge": {...} }`；前端弹窗确认后，附带 `trust_fingerprint: "<SHA256:...>"` 重新提交，后端校验一致后写入 `known_host_keys` 并继续登录流程。

---

### 4. 登录限流与失败计数

#### [NEW] `internal/api/login_throttle.go`
- 基于内存（`map[string]*bucket` + 锁，可后续替换为 `golang.org/x/time/rate`）实现：
  - 维度 1：源 IP，10 分钟内失败 ≥ 5 次 → 锁定 15 分钟。
  - 维度 2：`host:port:username`，10 分钟内失败 ≥ 5 次 → 锁定 15 分钟。
  - 本地模式：源 IP 维度 + 固定 key `__local__`，复用同一限流器。
- 失败响应统一 `429 Too Many Requests` + `Retry-After` 头；不向客户端透露"账号不存在"与"密码错误"的区别，避免枚举。
- 所有限流命中事件写入 `audit_events`。

---

### 5. 后端服务重构与 Dual Mode 适配 (`internal/service/...`)

我们重构所有的读取与命令执行层，使其在 `context.Context` 携带 `*ssh.Client` 时通过远程执行，不携带时继续使用本地机制（Dual Mode，中文释义：双模执行）：

#### [MODIFY] [systemctl.go](file:///D:/code/ServerLite/internal/service/systemd/systemctl.go)
- 修改 `execCommand` 逻辑：当检测到 `context.Context` 中存在 `*ssh.Client` 时，调用 `sshClient.NewSession()` 并在远程机器上运行 `systemctl`，否则维持本地 `exec.CommandContext` 运行。

#### [MODIFY] [socket.go](file:///D:/code/ServerLite/internal/service/docker/socket.go)
- 改进 `SocketLister` 的 `http.Transport.DialContext`：
  - 尝试从 `ctx` 提取 `*ssh.Client`。若存在，执行 `sshClient.Dial("unix", "/var/run/docker.sock")` 建立 Unix 隧道；
  - 若不存在，维持本地 socket 拨号。
- **权限探测**：在 SocketLister 初始化或首次拉容器列表时，远端若返回 `permission denied`（即 SSH 用户不在 `docker` 组），向调用方返回明确错误 `ErrDockerPermissionDenied`，由 API 层映射成 `403` + 友好文案 "当前 SSH 用户无 docker 套接字访问权限，请将其加入 docker 组或改用 root 登录"。

#### [MODIFY] [parser.go](file:///D:/code/ServerLite/internal/service/nginx/parser.go) 与 [client.go](file:///D:/code/ServerLite/internal/service/nginx/client.go)
- 读取路径：当检测到 `ctx` 中存在 `*ssh.Client` 时，不再调用 `os.ReadDir` 和 `os.ReadFile`。通过 SSH 会话执行 `find /etc/nginx/sites-available -maxdepth 1 -type f` 扫描文件，使用 `cat /etc/nginx/sites-available/<file>` 获取配置源文件内容。
- **写入路径**（补齐原方案遗漏）：抽象 `nginxFS` 接口，远程模式通过 `github.com/pkg/sftp` 写入临时文件 → `sshClient` 执行 `mv` 原子替换 → `nginx -t` 校验 → `systemctl reload nginx`（任一步失败即回滚到 `.bak`）。本地模式继续走 `os.WriteFile` + `exec`。
- 远端 reload 失败时，必须返回原始 `nginx -t` 输出供前端显示，不要吞掉错误。

---

### 6. API 路由与网关鉴权 (`internal/api`)

#### [MODIFY] [auth_handlers.go](file:///D:/code/ServerLite/internal/api/auth_handlers.go)
- 重构 `Login` 处理器以支持两种登录载荷：
  - **远程主机 (SSH)**：
    - `host` (IP/Domain)、`port` (int)、`username` (string)
    - `auth_type` ('password' 或 'private_key')
    - `credential` (密码明文 或 私钥明文)
    - `passphrase` (可选的私钥解密密码)
    - `trust_fingerprint` (可选；TOFU 流程二次提交时携带)
    - 处理器流程：限流校验 → 调用 `ssh_dialer.Dial`：
      - 若需 TOFU 确认 → 返回 `409` + `host_key_challenge`；
      - 若指纹冲突 → 返回 `401` + 审计告警；
      - 若成功 → 将 `*ssh.Client` 存入内存 `SessionManager`，向浏览器写入 Session Cookie 与 CSRF Cookie。
    - **凭证字段绝不写入任何日志**（包括 debug 级别），统一在结构体上加 `MarshalJSON` 屏蔽。
  - **本地主机**：
    - `is_local = true` + `gateway_password`
    - 处理器对 `gateway_password` 做 `subtle.ConstantTimeCompare`（中文释义：常量时间比较，防计时侧信道）；一致则创建一个不包含 `SSHClient` 的本地 Session 写入 Cookie。
    - 若 `SERVERLITE_ADMIN_PASSWORD` 未设置，本地模式直接返回 `403 Local mode disabled`。

#### [MODIFY] [auth_middleware.go](file:///D:/code/ServerLite/internal/api/auth_middleware.go)
- 从 Cookie 中提取 `serverlite_session` Token。
- 在内存 `SessionManager` 中查找。若不存在或过期，返回 `401 Unauthorized`。
- 对所有非 GET/HEAD/OPTIONS 请求，强制校验 `X-CSRF-Token` 与 Session.CSRFToken 一致，否则 `403 CSRF token mismatch`。
- 若存在且为远程模式，将 `Session.SSHClient` 注入 `r.Context()`。
- 若存在且为本地模式，不注入 SSH Client（使下游服务默认执行本地逻辑）。
- 同时在 Context 中存储 `Session.HostInfo` 与 `Session.RemoteAddr` 供审计使用。

#### Cookie 属性
- `serverlite_session`: `HttpOnly; Secure; SameSite=Strict; Path=/`
- `serverlite_csrf`: `Secure; SameSite=Strict; Path=/`（前端 JS 可读，便于注入到请求头；不要 HttpOnly）

---

### 7. 启动配置与 HTTPS 强制 (`cmd/serverlite`)

#### [MODIFY] `cmd/serverlite/main.go`（或现有 main 入口）
- 启动时读取以下环境变量：
  - `SERVERLITE_LISTEN`（默认 `127.0.0.1:8443`）
  - `SERVERLITE_TLS_CERT` / `SERVERLITE_TLS_KEY`
  - `SERVERLITE_ADMIN_PASSWORD`（未设置则禁用本地模式）
  - `SERVERLITE_SESSION_TTL`（默认 `24h`）
  - `SERVERLITE_ALLOW_PLAINTEXT`（默认 `0`）
- 启动校验逻辑：
  1. 若监听地址解析后非 loopback 且未提供 TLS 证书且 `SERVERLITE_ALLOW_PLAINTEXT != 1` → `log.Fatal` 并打印整改指引；
  2. 启用 TLS 时使用 `tls.Config{MinVersion: tls.VersionTLS12, PreferServerCipherSuites: true}`；
  3. HTTP 响应统一加 `Strict-Transport-Security: max-age=31536000`、`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`。

---

### 8. 前端架构升级 (`web/src`)

#### [MODIFY] [LoginView.vue](file:///D:/code/ServerLite/web/src/views/LoginView.vue)
- 提供两个 Tab：
  - **Tab 1: 远程主机 (SSH)**
    - 左侧"主机簿"列表（来自 `GET /api/v1/hosts`），点击预填 host/port/username；下方"添加到主机簿"复选框，登录成功后将非敏感字段保存。
    - 表单字段：名称、SSH Host、SSH Port（默认 22）、用户名、认证方式切换（密码 / 私钥）、凭证、私钥口令（可选）。
    - 当后端返回 `409 host_key_challenge` → 弹出"首次连接到 `host:port`，Host Key 指纹为 `SHA256:xxxx`，是否信任？"确认对话框；用户点击信任后附带 `trust_fingerprint` 重提。
    - 当后端返回 `401 host_key_mismatch` → 显眼红色横幅提示可能的中间人攻击，**禁止**提供一键覆盖入口（必须 CLI 手工删 `known_host_keys` 行）。
  - **Tab 2: 本地主机**
    - 仅一个输入框：网关管理密码（对应 `SERVERLITE_ADMIN_PASSWORD`）。
- 所有 state-changing 请求统一 axios/fetch 拦截器注入 `X-CSRF-Token`（从 `serverlite_csrf` Cookie 读取）。
- 登录成功后跳转主面板，前端不保存任何凭证到 `localStorage` / `sessionStorage`。

#### [MODIFY] [AppShell.vue](file:///D:/code/ServerLite/web/src/layouts/AppShell.vue)
- 顶部栏展示当前登录的会话主机名称（如 `管理中: My Server (192.168.1.100)` 或 `管理中: Local Host`）。
- 顶部栏新增"切换主机"快捷操作（等价于 Logout 后回登录页选择另一台主机簿条目）。
- 点击"注销（Logout）"或"断开连接"，调用 `POST /api/v1/auth/logout` → 后端 `DestroySession` 关闭 SSH 连接 → 清除 Cookie → 返回登录页。
- 网关重启或 Session 过期，前端在收到 `401` 时自动跳回登录页并提示"会话已结束，请重新登录"。

---

### 9. 既有用户管理模块下架（一致性收尾）

旧的多用户体系与新模型不兼容，需统一删除/隐藏，避免出现死路由：

- [REMOVE] [internal/api/users.go](file:///D:/code/ServerLite/internal/api/users.go) 及对应路由注册。
- [REMOVE] [internal/auth/user.go](file:///D:/code/ServerLite/internal/auth/user.go)、[password.go](file:///D:/code/ServerLite/internal/auth/password.go)、[permissions.go](file:///D:/code/ServerLite/internal/auth/permissions.go)、[store.go](file:///D:/code/ServerLite/internal/auth/store.go) 中与用户表/会话表持久化相关的实现及其测试。
- [REMOVE] [internal/store/sqlite/auth_store.go](file:///D:/code/ServerLite/internal/store/sqlite/auth_store.go) 与对应测试。
- [REMOVE] [web/src/views/UsersView.vue](file:///D:/code/ServerLite/web/src/views/UsersView.vue) 与左侧导航中的"用户管理"入口。
- 新增一次性向前迁移：`DROP TABLE auth_users; DROP TABLE auth_sessions;`（保留 `audit_events`，新增 `hosts` / `known_host_keys`）。
- 原型 `prototype.html` 中若有"用户管理"页面，确认是否一并下架；如需保留概念，改为"操作员审计"只读视图。

---

## 验证与回退演练计划

### 自动化验证
- 单元测试：
  - `SessionManager` 并发创建/销毁、过期清理、`DestroySession` 必关闭底层 `*ssh.Client`（用 mock 验证 `Close()` 被调用）。
  - `ssh_dialer` 的 Host Key TOFU 三态：未知 → challenge；一致 → 放行；不一致 → 拒绝。
  - `login_throttle` 的 IP / host:port 双维度计数与解锁。
  - `auth_middleware` 的 CSRF 校验：GET 不校验，POST 缺 token / 错 token / 正确 token 三种路径。
  - `nginx` 模块远程写入：sftp 写入失败、`nginx -t` 失败、`reload` 失败三种回滚路径。
  - `docker.SocketLister` 远端 `permission denied` 错误映射。
- 启动校验测试：非 loopback + 无 TLS + 未设 `ALLOW_PLAINTEXT` → 进程退出码非 0。
- 运行 `go test ./...` 与 `go test -tags=integration ./...`。
- 运行 `go run ./cmd/api-docs` 更新接口文档；OpenAPI 中应包含 `409 host_key_challenge` 响应样例与 `X-CSRF-Token` header 描述。

### 手动功能测试
- **远程 SSH 首次登录（TOFU）**：
  1. 启动网关，监听 `127.0.0.1:8443` 并配置自签 TLS。
  2. 在登录页 Tab 1 输入本机 SSH 凭证。
  3. 验证浏览器弹出 Host Key 指纹确认框；确认后成功进入面板。
  4. 退出再登录，验证不再弹确认框。
- **Host Key 不一致防护**：
  1. 手工修改 `known_host_keys` 中目标主机指纹后重登。
  2. 验证返回 `401` 与红色横幅提示，且未建立 SSH 连接。
- **本地管理登录**：
  1. 在启动网关时设置 `SERVERLITE_ADMIN_PASSWORD=my-secure-password`。
  2. 在登录页 Tab 2 输入 `my-secure-password`，验证能直接管理网关所在机器。
  3. 取消该环境变量重启，验证 Tab 2 提交返回 `403 Local mode disabled`。
- **限流验证**：
  1. 用错误密码连续提交 6 次。
  2. 第 6 次起返回 `429` + `Retry-After`，且审计日志记录限流命中。
- **CSRF 验证**：
  1. 登录后用 `curl` 仅携带 Session Cookie、不带 `X-CSRF-Token` 触发任意 POST。
  2. 验证返回 `403 CSRF token mismatch`。
- **Nginx 远程编辑**：
  1. 编辑某 site 配置，故意写错语法。
  2. 验证 `nginx -t` 失败时回滚 `.bak`、UI 显示原始报错、reload 未触发。
- **Docker 权限提示**：
  1. 用一个不在 `docker` 组的 SSH 用户登录。
  2. 验证容器列表页显示 "当前 SSH 用户无 docker 套接字访问权限" 提示，而非空白或转圈。
- **Session 自动关闭与重启保护**：
  1. 重启后端 ServerLite 进程。
  2. 验证前端后续请求自动跳转回登录页，且旧的 SSH 物理连接已被网关妥善释放（通过远端 `who` / `ss` 观察）。

### 回退演练
- 保留旧分支 tag `pre-stateless-gateway`，若线上发现严重缺陷可直接回滚二进制；数据库迁移为新增表，回滚时 `DROP TABLE hosts; DROP TABLE known_host_keys;` 即可，无数据迁移风险。
