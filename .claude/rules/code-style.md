# 代码风格规范

## Go

- 遵循 [Effective Go](https://go.dev/doc/effective_go) 与 Google Go Style Guide
- 用 `gofmt -s` 与 `golangci-lint run`（配置见 `.golangci.yml`）
- 包名小写单数，避免 `util` `common` `helpers` 这种垃圾筐
- 错误处理：
  - 用 `fmt.Errorf("...: %w", err)` 包装并保留链
  - 对调用方需要区分的错误，定义 sentinel error 或自定义 error type
  - 禁止 `_ = someFunc()` 忽略 error，确实要忽略请加注释说明原因
- 日志：用 `log/slog`，字段化输出，禁止 `fmt.Println` debug 残留
- 测试：表驱动 + 子测试（`t.Run`），文件名 `*_test.go` 与被测同包

## 前端 (Vue 3)

- TypeScript 严格模式开启
- 组件用 `<script setup lang="ts">` 单文件组件
- 样式优先使用 CSS 变量（沿用 prototype.html 的命名）
- 状态管理：简单用 `reactive()` / `ref()`，复杂用 Pinia
- 命名：组件 PascalCase，组合式函数 `useXxx`，工具函数 camelCase

## 通用

- 函数行数 > 60 行需要拆分或加注释解释
- 圈复杂度 > 10 必须重构
- 公共 API（导出函数 / 路由 handler / 组件 props）必须有注释
- TODO 必须带 issue 链接：`// TODO(#123): 描述`
