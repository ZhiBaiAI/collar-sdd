---
name: collar-specs
description: 确认功能行为变化、并行规格或验收差异时使用。局部修复无需建立新规格。
---

先读 docs/specs/README.md，执行 sh scripts/collar-status.sh 查找相关功能。稳定迭代更新经确认的主规格，只有并行或并存才新建 PATCH。验收项附实际验证入口。

复查时按每条验收项比对代码、测试和可观察结果。列出位置、差异与可选处理，禁止按代码自动改写意图。未经确认不得执行合并。
