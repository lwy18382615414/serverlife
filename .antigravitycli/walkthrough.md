# 变更说明（Walkthrough）：实现 Nginx 站点只读视图

我们已经顺利实现了“Nginx 站点管理”只读视图及其配套 API 与文档，并已完成重启。以下是本次变更的说明：

## 变更文件与内容

### Go 后端代码 (`internal/service/nginx` & `internal/api`)
1. **[NEW] [client.go](file:///D:/code/ServerLite/internal/service/nginx/client.go)**
   - 定义了 Nginx 虚拟站点的属性结构（`Site`）和只读接口 `Lister` 声明。
2. **[NEW] [fixture.go](file:///D:/code/ServerLite/internal/service/nginx/fixture.go)**
   - 提供了本地/Windows 开发调试下的虚拟回退仿真站点数据（如反代站点 `api.example.com`、静态映射 `example.com` 等）和标准的虚拟 Nginx 配置源文件内容。
3. **[NEW] [parser.go](file:///D:/code/ServerLite/internal/service/nginx/parser.go)**
   - 编写了纯 Go 的配置文件分析器，通过扫描 `/etc/nginx/sites-enabled` 或指定目录，逐行并用正则提取 `listen`、`server_name`、`ssl_certificate`、`proxy_pass` 和 `root` 规则。
   - 提供了防止路径穿越（Path Traversal）安全漏洞的配置读取逻辑。
4. **[NEW] [service_test.go](file:///D:/code/ServerLite/internal/service/nginx/service_test.go)**
   - 编写了服务层列表扫描和正则分析器的单元测试，保障解析的准确性。
5. **[NEW] [nginx.go](file:///D:/code/ServerLite/internal/api/nginx.go)**
   - 实现了接口 `List` (获取站点列表) 和 `GetConfig` (读取站点 Nginx 配置文件源文本)。
6. **[MODIFY] [router.go](file:///D:/code/ServerLite/internal/api/router.go)**
   - 挂载了 `/nginx/sites` 与 `/nginx/sites/{filename}/config` 路由，仅向 `system:read` 权限角色开放。
7. **[MODIFY] [catalog.go](file:///D:/code/ServerLite/internal/api/catalog.go)**
   - 登记了两个 Nginx API 端点数据，运行 `go run ./cmd/api-docs` 完成了接口文档 [docs/api.md](file:///D:/code/ServerLite/docs/api.md#L457) 的刷新。

### Vue 前端代码
1. **[NEW] [NginxView.vue](file:///D:/code/ServerLite/web/src/views/NginxView.vue)**
   - 开发了 Nginx 站点视图：
     - **表格列表**：清晰展示站点配置文件名、对应 server_names、监听端口（HTTPS 带有安全锁标）、映射静态根目录或反向代理目标、以及符号链接的启用状态。
     - **筛选器**：支持域名模糊检索、反代/静态站点过滤、以及 SSL 状态筛选。
     - **配置文本弹窗**：以黑色极简代码预览器框展示配置文件，内置“一键复制代码”和“手动刷新配置”工具。
2. **[MODIFY] [router.ts](file:///D:/code/ServerLite/web/src/router.ts)**
   - 注册了 Nginx 页面路由，与 sidebar 绑定。
3. **[MODIFY] [nav.ts](file:///D:/code/ServerLite/web/src/nav.ts)**
   - 更新 `nginx` 的 live 标记为 `true`，解除占位页面绑定。

## 编译与测试结果

- **TypeScript 类型检查**：运行 `npm run typecheck` 通过，无编译错误。
- **前端生产构建**：运行 `npm run build` 成功。
- **整包单元测试**：运行 `go test ./...` 包含新增的 Nginx 解析测试用例在内全部成功通过。
- **热重启后台服务**：已在后台重新拉起 `serverlite.exe` 并配置了 `SERVERLITE_NGINX_MODE=fixture`，热装载成功。
