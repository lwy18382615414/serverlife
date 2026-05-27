---
name: security-review
description: 对待提交或待发布的代码做安全审计。涉及认证 / 授权 / 加密 / 输入校验 / 注入风险 / SSRF / 文件上传 / 反序列化 / 密钥泄露 / 容器逃逸 / 任何处理外部输入的代码改动时触发。也用于审计 SQL 迁移、Dockerfile、nginx 配置、CI workflow 的安全风险。
---

# 安全审计工作流

## 触发场景

- 代码涉及外部输入（HTTP handler、文件上传、命令拼接、SQL 查询）
- 涉及认证、权限、加密、密钥
- 修改 Dockerfile / nginx 配置 / systemd unit
- 修改 CI/CD workflow（特别是包含 secrets 的）
- 准备发布前的最终审查

## 审计 checklist

### 注入类
- SQL 注入：所有 SQL 都用参数化（`?` 占位符），禁止字符串拼接
- 命令注入：`exec.Command` 参数必须是切片形式，禁止 `sh -c` 拼接用户输入
- 路径穿越：所有用户输入的文件路径必须 `filepath.Clean` + 前缀检查
- 模板注入：禁止用户输入直接进 HTML/SQL/Shell 模板

### 认证 & 授权
- 每个 HTTP handler 都要明确标注所需角色（用 middleware 或注释）
- 敏感操作必须验证 CSRF token
- session/token 必须 HttpOnly + Secure + SameSite=Strict
- 密码必须 bcrypt（cost ≥ 12）或 argon2id，禁止 md5/sha1

### 密钥与配置
- 不出现硬编码密钥（用 gitleaks 扫）
- `.env`、`*.pem`、`*.key` 必须在 .gitignore
- log 中不打印 Authorization / Cookie / 密码字段

### 危险操作
- 删除 / 重置 / 覆盖类 API 必须二次确认
- 文件上传：限制 MIME、扩展名、大小，存放路径不可被浏览器执行
- 反向代理目标限制白名单，防 SSRF

### 容器与系统
- Dockerfile 不用 root 运行业务
- 不暴露 docker.sock 给容器
- nginx 配置 `server_tokens off`，`add_header X-Frame-Options DENY`

## 输出格式

按严重级别分组：
- **🔴 必修**：可被远程利用 / 权限提升 / 数据泄露
- **🟡 建议**：纵深防御缺失 / 配置不严格
- **🟢 加固**：可选的安全增强

每条引用具体文件:行号，给出修复 diff 草稿。
