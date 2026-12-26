# Collar SDD 开发入口

项目为不同语言和编码工具提供轻量规格、项目接入和分级验证。新项目目标是 15 分钟内完成配置与首次快检。每次开发先读[通用约定](docs/runbook/conventions.md)。

## 仓库地图

- 命令入口位于 `scripts/collar-*.sh`。实现位于 `scripts/collar/`，文件归属以 `files.txt` 为准。
- `collar.yaml` 管理本仓库写入范围、关联验证和外置逻辑路径。项目初始配置单独存放在 `scripts/collar/starter/`。
- `.agents/skills/` 存放开发技能。`examples/`、`extensions/`、`tests/` 分别存放示例、选装内容与模板回归测试。

## 快速命令

| 时机 | 命令 |
|---|---|
| 环境检查 | `sh scripts/collar-doctor.sh` |
| 局部验证 | `sh scripts/collar-verify.sh fast` |
| 提交前 | `sh scripts/collar-verify.sh commit` |
| 发布或重大改动 | `sh scripts/collar-verify.sh release` |
| 规格索引与在途事项 | `sh scripts/collar-status.sh` |

## 知识库导航

- [分级规则](docs/runbook/commit-gate.md)按实际影响判断。局部改动免写规格，行为变化先明确验收标准，架构及权限变化先评审。
- [规格](docs/specs/README.md)以确认过的意图为准。代码偏离时只报差异，交人决策。
- [架构](docs/architecture/README.md)记录高成本决策。[运行指南](docs/runbook/README.md)包含验证、可靠性、排障与交接。
