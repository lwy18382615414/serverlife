# ServerLite 当前架构

## 阶段

- 目前是最小可运行脚手架。
- 目标仍然是 Go 后端 + Vue 3 前端 + 单二进制交付。

## 已落地

- `/api/v1/health` 健康检查。
- 统一 JSON envelope。
- 危险操作确认 helper。
- Vue/Vite 暗色工作台壳。
- 前端构建输出到 `internal/webui/dist`，供 Go `go:embed` 使用。
- SQLite 持久化认证数据：用户、bcrypt 密码哈希、session token hash。

## 运行参数

- `-addr`：HTTP 监听地址，默认 `:9090`。
- `-db`：SQLite 数据库路径，默认 `serverlite.sqlite3`。
- `SERVERLITE_ADMIN_PASSWORD` / `SERVERLITE_ADMIN_PASSWORD_FILE`：首次创建管理员时使用；如果管理员已存在会跳过创建。

## 后续扩展顺序

1. 审计日志。
2. systemd / Docker / Nginx 只读视图。
3. destructive API 与审计日志联动。
4. sqlite 迁移文件化与 sqlc 查询生成。
