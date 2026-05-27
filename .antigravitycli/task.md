# 任务列表：实现 Nginx 站点只读视图

- [x] 创建 `internal/service/nginx/client.go` 定义核心结构和 Lister 接口。
- [x] 创建 `internal/service/nginx/fixture.go` 实现 Fixture 模拟配置数据（用于本地/非 Linux 环境）。
- [x] 创建 `internal/service/nginx/parser.go` 实现基于正则表达式的文件系统配置解析器。
- [x] 创建 `internal/service/nginx/service.go` 实现配置扫描服务封装。
- [x] 创建 `internal/api/nginx.go` 实现 HTTP API 接口。
- [x] 在 `internal/api/router.go` 中初始化并挂载 Nginx 路由。
- [x] 更新 `internal/api/catalog.go` 并在完成 API 时同步运行 `go run ./cmd/api-docs` 刷新接口文档。
- [x] 创建 `web/src/views/NginxView.vue` 开发前端主页、站点状态和配置详情展示弹窗。
- [x] 修改 `web/src/router.ts` 和 `web/src/nav.ts` 更新路由映射（设置 `live: true`）。
- [x] 编译验证：运行 `npm run typecheck` & `npm run build`。
- [x] 后端测试与打包：运行 `go test ./...` 并编译单二进制程序。
