---
description: 构建并部署到目标环境
argument-hint: "<staging|prod>"
---

构建并部署到环境: $ARGUMENTS

## 前置检查

1. 确认当前在 `main` 分支且工作区干净（`git status`）
2. 确认所有 CI checks 通过（`gh pr list --state merged --limit 1` 看最近合并）
3. 如果目标是 prod，要求用户输入版本号确认

## 步骤

1. 拉取最新代码 `git pull --ff-only`
2. 运行测试 `make test`
3. 构建 `make build` → 产物在 `dist/serverlite`
4. 计算并打印产物 SHA256
5. 根据 $ARGUMENTS：
   - **staging**：scp 到 staging 主机，重启服务，curl 健康检查
   - **prod**：触发 `gh workflow run deploy.yml -f env=prod -f version=<版本>`
6. 部署后 5 分钟内观察日志：`ssh <host> 'journalctl -u serverlite -f'`

## 回滚

如果 5 分钟内出现错误率上升 / 健康检查失败：
- staging：直接 scp 上一版二进制覆盖
- prod：触发 `gh workflow run rollback.yml`

## 注意

- 永远不要跳过测试步骤
- prod 部署必须先在 staging 验证至少 24 小时
