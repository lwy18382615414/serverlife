package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"serverlite/internal/api"
)

const outputPath = "docs/api.md"
const openAPIOutputPath = "docs/openapi.json"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var buffer bytes.Buffer
	writeHeader(&buffer)
	for _, route := range api.RouteDocs() {
		writeRoute(&buffer, route)
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create docs dir: %w", err)
	}
	if err := os.WriteFile(outputPath, buffer.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write api docs: %w", err)
	}
	openAPI, err := json.MarshalIndent(api.OpenAPIDocument("dev"), "", "  ")
	if err != nil {
		return fmt.Errorf("marshal openapi docs: %w", err)
	}
	if err := os.WriteFile(openAPIOutputPath, append(openAPI, '\n'), 0o644); err != nil {
		return fmt.Errorf("write openapi docs: %w", err)
	}
	return nil
}

func writeHeader(buffer *bytes.Buffer) {
	buffer.WriteString("# ServerLite API 文档\n\n")
	buffer.WriteString("> 本文件由 `go run ./cmd/api-docs` 生成。新增后端 API 时，请先补 `internal/api.RouteDocs()` 元数据，再由 hook 自动刷新本文档。\n\n")
	buffer.WriteString("## 通用约定\n\n")
	buffer.WriteString("- API 前缀：`/api/v1`\n")
	buffer.WriteString("- 成功响应：`{ \"data\": ... }`\n")
	buffer.WriteString("- 错误响应：`{ \"error\": { \"code\", \"message\", \"details\" } }`\n")
	buffer.WriteString("- 认证方式：浏览器优先使用 `serverlite_session` HttpOnly cookie；API/CLI 可使用 `Authorization: Bearer <token>`。\n")
	buffer.WriteString("- CSRF：使用 cookie 认证的 `POST` / `PUT` / `PATCH` / `DELETE` 请求需要把 `serverlite_csrf` cookie 值作为 `X-CSRF-Token` header 传回；Bearer token 认证不需要。\n")
	buffer.WriteString("- 交互式文档：`/api/v1/swagger`；OpenAPI JSON：`/api/v1/openapi.json`。\n")
	buffer.WriteString("- 文档更新：提交前 hook 会自动运行 `go run ./cmd/api-docs` 并刷新本文档。\n\n")
	buffer.WriteString("## 接口列表\n\n")
	buffer.WriteString("| Method | Path | 说明 | 认证 |\n")
	buffer.WriteString("|---|---|---|---|\n")
	for _, route := range api.RouteDocs() {
		buffer.WriteString(fmt.Sprintf("| `%s` | `%s%s` | %s | %s |\n",
			route.Method,
			"/api/v1",
			route.Path,
			escapeTable(route.Summary),
			escapeTable(route.Auth),
		))
	}
	buffer.WriteString("\n")
}

func writeRoute(buffer *bytes.Buffer, route api.RouteDoc) {
	buffer.WriteString(fmt.Sprintf("## `%s /api/v1%s`\n\n", route.Method, route.Path))
	buffer.WriteString(route.Summary + "\n\n")
	buffer.WriteString(fmt.Sprintf("- 认证：%s\n", route.Auth))
	if route.Request != "" {
		buffer.WriteString(fmt.Sprintf("- 请求：%s\n", route.Request))
	}
	if route.Success != "" {
		buffer.WriteString(fmt.Sprintf("- 成功状态码：`%s`\n", route.Success))
	}
	if len(route.Errors) > 0 {
		buffer.WriteString("- 常见错误：`" + strings.Join(route.Errors, "`、`") + "`\n")
	}
	if len(route.Notes) > 0 {
		buffer.WriteString("- 备注：\n")
		for _, note := range route.Notes {
			buffer.WriteString("  - " + note + "\n")
		}
	}
	buffer.WriteString("\n")

	if route.RequestBody != "" {
		buffer.WriteString("请求示例：\n\n")
		buffer.WriteString("```json\n" + route.RequestBody + "\n```\n\n")
	}
	if route.Response != "" {
		buffer.WriteString("响应示例：\n\n")
		buffer.WriteString("```json\n" + route.Response + "\n```\n\n")
	}
}

func escapeTable(value string) string {
	return strings.ReplaceAll(value, "|", "\\|")
}
