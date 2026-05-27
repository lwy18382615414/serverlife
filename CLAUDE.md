# ServerLite

轻量级服务器管理面板。单二进制部署，自带 Web UI，覆盖系统服务 / Docker / Nginx / 数据库 / SSL / 备份 / 用户权限等场景。

## 项目结构（计划）

```
ServerLite/
├── cmd/serverlite/         # 主程序入口
├── internal/
│   ├── api/                # HTTP API handler
│   ├── service/            # 业务逻辑层（services, docker, nginx ...）
│   ├── store/              # 数据持久化
│   └── auth/               # 认证与权限
├── web/                    # 前端（SPA，构建产物嵌入二进制）
├── docs/                   # 文档
└── prototype.html          # 设计原型（参考 ~/Desktop/prototype.html）
```

## 技术约束

- **后端**：Go 1.22+，标准库优先，最小化第三方依赖。HTTP 框架用 `net/http` + `chi`，数据库用 `sqlite` + `sqlc`。
- **前端**：单文件原型已有暗色设计语言，正式版用 Vue 3 + Vite，复用原型的 CSS 变量与组件结构。
- **打包**：前端 build 产物通过 `go:embed` 嵌入二进制，最终交付单文件。
- **数据库迁移**：仅向前迁移，每个迁移单独 SQL 文件，禁止 in-place 修改已发布迁移。
- **平台**：Linux（Ubuntu 22.04+ / Debian 12+ / CentOS 9+），不支持 Windows / macOS 作为目标部署平台。

## AI 行为约定

- 默认按 P0 修复 → 模块完整度 → 细节打磨的优先级处理任务，不在原型阶段过度工程化。
- 危险操作（删除文件、修改 schema、重写大段代码）必须先说明计划并征求确认。
- 提交代码前必须本地通过 `make test` 与 `make lint`，禁止 `--no-verify` 跳过 hook。
- 文档与注释默认中文，标识符与日志保持英文。

## 模块化规则

详细规范散布于 `.claude/rules/`：

@.claude/rules/code-style.md
@.claude/rules/testing.md
@.claude/rules/api-conventions.md

## 设计原型

UI 与产品形态以 `~/Desktop/prototype.html` 为准（暗色单文件原型，含 17 个页面与 6 个核心闭环）。开发新模块前请先查阅原型对应页面。
