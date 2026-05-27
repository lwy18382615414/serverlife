---
name: deploy
description: 把 ServerLite 构建并部署到 staging 或 prod 主机。当用户提到"部署"、"发布"、"上线"、"deploy"、"ship"、"推到 staging/prod" 时触发。也用于回滚 (rollback) 与发版前的检查清单。涉及 make build / scp / gh workflow run / systemd restart 时使用。
---

# 部署工作流

## 前置检查

1. 当前分支是 `main` 且工作区干净（`git status` 必须 clean）
2. 与 origin/main 同步（`git fetch && git status -uno` 不能有 ahead/behind）
3. 最近一次 CI 在 main 上是 green（`gh run list --branch main --limit 1`）
4. `CHANGELOG.md` 已更新且含本次版本号

## 标准流程

### staging

```bash
make test          # 必须全绿
make build         # 产物 dist/serverlite
sha256sum dist/serverlite | tee dist/serverlite.sha256
scp dist/serverlite* staging:/opt/serverlite/
ssh staging 'systemctl restart serverlite && sleep 3 && curl -fsS localhost:9090/api/v1/health'
```

部署后观察 5 分钟日志：
```bash
ssh staging 'journalctl -u serverlite -f --since "5 minutes ago"'
```

### prod

prod 必须先在 staging 跑通 ≥ 24 小时，且无新增 error 级日志。

```bash
gh workflow run deploy.yml \
  -f env=prod \
  -f version=$(git describe --tags --abbrev=0)
gh run watch
```

部署后 15 分钟内观察：
- 错误率（Prometheus `rate(http_requests_total{status=~"5.."}[5m])`）
- p95 延迟（`histogram_quantile(0.95, ...)`）
- 关键业务指标（登录成功率、备份成功率）

## 回滚

任何一个以下条件触发回滚：
- 5xx 错误率超过 1%
- p95 延迟超过基线 3 倍
- 健康检查连续 3 次失败

回滚动作：
```bash
# staging
scp staging:/opt/serverlite/serverlite.prev staging:/opt/serverlite/serverlite
ssh staging 'systemctl restart serverlite'

# prod
gh workflow run rollback.yml -f env=prod
```

## 部署后清单

- [ ] 在 `#deploys` 频道发布发版消息
- [ ] 标记 GitHub release
- [ ] 关闭本次发版关联的 issues
- [ ] 更新文档站点版本号

## 红线（绝不允许）

- ❌ 跳过 `make test`
- ❌ 直接 prod 而未经 staging
- ❌ 周五下午 5 点后部署 prod
- ❌ 在没有回滚预案的情况下做大版本升级
