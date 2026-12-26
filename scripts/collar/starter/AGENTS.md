# ⟨项目名称与业务目标⟩

开发前阅读[通用约定](docs/runbook/conventions.md)。按[改动影响](docs/runbook/commit-gate.md)选择验证和评审范围。代码偏离规格时只报差异，交人决策。

## 仓库地图

⟨填写模块职责、开发入口、端口和受保护目录⟩

## 快速命令

- 启动项目用 ⟨填写命令⟩。
- 执行 `sh scripts/collar-verify.sh fast` 快检，提交和发布分别选择 `commit`、`release`。
- 用 `sh scripts/collar-doctor.sh` 检查项目配置和提交钩子。

## 知识库导航

[功能意图](docs/specs/README.md) · [架构](docs/architecture/README.md) · [运行指南](docs/runbook/README.md)
