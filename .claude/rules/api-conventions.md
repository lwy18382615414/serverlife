# API 设计与使用约定

## URL 设计

- 一律 `/api/v1/...` 前缀，主版本号变更（v1 → v2）才能破坏兼容性
- 资源用复数名词：`/api/v1/containers`、`/api/v1/sites`
- 嵌套不超过 2 层：`/api/v1/sites/{id}/locations` ✅，再深就拆 endpoint
- 动作型 endpoint 用 verb 子路径：`/api/v1/containers/{id}/restart` (POST)

## HTTP 方法语义

| 方法 | 用途 | 幂等 |
|---|---|---|
| GET | 查询 | 是 |
| POST | 创建 / 触发动作 | 否 |
| PUT | 全量替换 | 是 |
| PATCH | 局部修改 | 否（约定上） |
| DELETE | 删除 | 是 |

## 响应格式

成功：
```json
{ "data": <payload> }
```

错误：
```json
{ "error": { "code": "INVALID_DOMAIN", "message": "域名格式不合法", "details": {...} } }
```

列表分页：
```json
{ "data": [...], "page": { "cursor": "...", "has_more": true } }
```

游标分页优先于 offset 分页（大表 offset 分页性能差且翻页不稳定）。

## 状态码

- `200` 查询成功
- `201` 创建成功（Location header 指向新资源）
- `202` 异步任务已接受
- `204` 无返回内容（DELETE 成功）
- `400` 参数错误（含详细 field 错误）
- `401` 未认证
- `403` 已认证但无权限
- `404` 资源不存在
- `409` 冲突（重复创建、版本冲突）
- `422` 业务规则不通过（参数格式 OK 但语义不通）
- `429` 限流
- `500` 服务端错误（含 trace_id 便于排查）

## 危险操作

- 任何不可逆的 destructive 操作（删除资源、覆盖配置）必须：
  - 接受 `?confirm=<resource_id>` query 参数，否则返回 412 Precondition Required
  - 记录操作审计日志
  - 高危操作（删除用户、清空数据库）额外要求 `X-Confirm-Token` header

## 长任务

- 超过 3 秒的操作（备份恢复、SSL 申请、应用安装）必须异步：
  - POST 立即返回 202 + `task_id`
  - 客户端 poll `/api/v1/tasks/{task_id}` 或订阅 SSE `/api/v1/tasks/{task_id}/events`

## 版本与弃用

- 弃用字段先标记 `Sunset` HTTP header + 文档警告，3 个版本后移除
- 破坏性变更必须升 v2 endpoint，v1 至少维护 6 个月
