---
description: 修复 GitHub issue
argument-hint: "<issue 编号或 URL>"
---

修复 issue: $ARGUMENTS

## 步骤

1. 用 `gh issue view $ARGUMENTS` 读取 issue 详情和讨论
2. 复述你对问题的理解（包括复现步骤、期望行为、当前行为）
3. 在代码库中定位问题：
   - 用 Grep / Glob 找到相关文件
   - Read 相关代码理解上下文
4. 给出修复方案并征求确认（除非问题非常明确）
5. 实施修复，包含：
   - 最小化的代码改动
   - 对应的回归测试
   - 如果改动影响 API/CLI，更新文档
6. 运行 `make test` 验证
7. 创建分支 `fix/issue-<编号>-<短描述>`，提交，说明里引用 `Fixes #<编号>`

## 注意

- 不要在主分支直接修复
- 如果发现 issue 描述与实际不符，先在 issue 下评论澄清，不要擅自扩大改动范围
