# AGENTS.md

## 项目概览

ServerLite 是轻量级服务器管理面板，目标是单二进制部署并内置 Web UI。后端计划使用 Go，前端计划使用 Vue 3 + Vite，前端构建产物通过 `go:embed` 嵌入二进制。目标部署平台是 Linux（Ubuntu 22.04+ / Debian 12+ / CentOS 9+），不支持 Windows/macOS 作为目标部署平台。

当前仓库仍处于脚手架与规范阶段：尚未包含 `go.mod`、`Makefile`、`cmd/`、`internal/`、`web/` 等源码结构。实现这些结构时遵循 [`CLAUDE.md`](./CLAUDE.md) 中的计划。

## 必读规范

详细规则以以下文件为准，避免在这里复制完整内容：

- [`CLAUDE.md`](./CLAUDE.md)：项目定位、计划目录、技术约束、AI 行为约定。
- [`.claude/rules/code-style.md`](./.claude/rules/code-style.md)：Go、Vue 3 与通用代码风格。
- [`.claude/rules/testing.md`](./.claude/rules/testing.md)：测试分层、覆盖率与危险操作测试要求。
- [`.claude/rules/api-conventions.md`](./.claude/rules/api-conventions.md)：API 路径、响应格式、状态码、危险操作与长任务约定。
- [`.claude/skills/security-review/SKILL.md`](./.claude/skills/security-review/SKILL.md)：安全审计 checklist（检查清单）。
- [`.claude/skills/deploy/SKILL.md`](./.claude/skills/deploy/SKILL.md)：构建、部署、回滚与发版红线。

不要把 `CLAUDE.local.md` 或 `.claude/settings.local.json` 的个人本地配置写入共享规范；它们已在 `.gitignore` 中忽略。

## 不可破坏的约束

- 危险操作（删除文件、修改 schema、重写大段代码）必须先说明计划并征求确认。
- 文档与注释默认中文；标识符与日志字段保持英文。
- 公共 API（导出函数、路由 handler、组件 props）必须有注释。
- 禁止残留 `fmt.Println` 调试输出；Go 日志使用 `log/slog` 并字段化。
- 禁止忽略 error；确需忽略时必须用注释说明原因。
- 错误包装使用 `fmt.Errorf("...: %w", err)` 保留错误链。
- 涉及外部输入、认证授权、加密、文件上传、SQL、命令执行、Docker/nginx/systemd/CI 的改动必须做安全审计。

## API 约定摘要

- 所有 API 使用 `/api/v1/...` 前缀，资源名用复数名词。
- 成功响应统一为 `{ "data": ... }`，错误响应统一为 `{ "error": { "code", "message", "details" } }`。
- 列表分页优先游标分页。
- destructive API 必须要求 `?confirm=<resource_id>`，否则返回 `412 Precondition Required`，并记录审计日志。
- 超过 3 秒的任务必须异步：`POST` 返回 `202 + task_id`，由客户端轮询 task endpoint 或订阅 SSE。

## 构建、测试与 lint

当前仓库尚未提供实际构建脚本；新增源码时应补齐并保持以下标准入口可用：

- `make test`：运行默认测试。
- `make lint`：运行 lint。
- `make build`：构建单二进制产物。
- `make test-integration`：运行集成测试。

Go 代码提交前至少应可通过 `gofmt -s` 和 `golangci-lint run`。每个 bug 修复必须带回归测试。涉及删除、重启、schema 修改的逻辑必须覆盖 dry-run、确认前不执行、失败回滚。

## 前端与 UI

正式前端使用 Vue 3 + TypeScript 严格模式，组件采用 `<script setup lang="ts">`。样式优先使用 CSS 变量，复用设计原型的暗色设计语言；当前仓库尚未包含 `prototype.html`，如后续加入，应以其为 UI 与产品形态基准。交互控件优先使用语义化 HTML（例如真实 `<button>`），保证键盘可达性。
