# Collar SDD 开发入口

项目为不同语言和编码工具提供轻量规格、项目接入和分级验证。新项目目标是 15 分钟内完成配置与首次快检。遵循[通用约定](docs/runbook/conventions.md)。

## 仓库地图

- Go 命令入口为 `cmd/collar/main.go`，实现和测试在仓库根目录。内置模板的文件归属见 `templates.txt`。
- `collar.yaml` 管理本仓库写入范围、关联验证和外置逻辑路径。项目初始配置单独存放在 `starter/`。
- `.agents/skills/` 存放开发技能。`examples/`、`extensions/` 分别存放示例和选装内容。

## 快速命令

开发环境使用 Git 和 Go 1.24+。下表中的 `collar` 在本仓库使用 `go run ./cmd/collar` 执行，确保验证当前源码和内置模板。

| 时机 | 命令 |
|---|---|
| 环境检查 | `collar doctor` |
| 局部验证 | `collar verify fast` |
| 独立项目安装与业务验收 | `go test -count=1 -run TestAcceptance -v .` |
| 提交前 | `collar verify commit` |
| 发布或重大改动 | `collar verify release` |
| 规格索引与在途事项 | `collar status` |

## 知识库导航

- 局部改动直接验证。已授权且预期明确的缺陷按目标修复。长期业务规则维护[规格](docs/specs/README.md)，意图冲突时先确认。
- 重大架构、权限、计费或数据迁移变更先评审确认。安装与升级参考[文件归属](docs/architecture/ADR/0003-template-ownership.md)、[独立命令](docs/architecture/ADR/0004-go-cli.md)和[维护规格](docs/specs/collar/maintenance/spec.md)。
- [独立项目验收](docs/runbook/testing.md)使用 Go 构建独立命令，在临时目录检查业务失败、修正与暂存区保护。无需账号或常驻服务。
- [架构](docs/architecture/README.md)记录高成本决策。[运行指南](docs/runbook/README.md)包含验证、可靠性与排障。
