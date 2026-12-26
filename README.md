# Collar SDD

[English](README.en.md) · [开发入口](AGENTS.md) · [变更记录](CHANGELOG.md)

Collar 为使用 AI 编码工具的项目提供开发入口、轻量规格和可执行检查。局部修复无需写文档。行为变化以已确认的主规格为准，架构、权限和计费变更先评审。

## 安装到新项目或已有仓库

准备 Git、POSIX sh、Python 3.9 以上和 PyYAML 6。在本模板根目录执行，目标必须是独立的项目目录。建议使用可供 Git 钩子访问的 Python 环境。

```sh
python3 -m pip install -r scripts/collar/requirements.txt
git init ../my-project
sh scripts/collar-init.sh --target ../my-project
sh scripts/collar-init.sh --target ../my-project --yes
```

已有仓库省略 git init。第一条初始化命令只预览。默认安装三项开发技能、核心文档、规格模板与检查工具。产品技能目录、业务源码、示例、研究资料和模板测试不参与安装。不会修改目标项目 Git 配置或暂存区。

1. 在目标项目填写 AGENTS.md 的业务目标、开发命令和模块职责。已有入口保留原文，需提供「快速命令」「知识库导航」两节。
2. 在 collar.yaml 中填写项目名称、允许写入的路径与三档验证命令。详见[配置示例](docs/runbook/testing.md)。未配置的验证阶段会失败。
3. 审阅脚本后在目标仓库执行以下命令。已有其他钩子时，请保留现有流程并整合验证命令。

```sh
cd ../my-project
sh scripts/collar-hooks.sh
sh scripts/collar-doctor.sh
sh scripts/collar-verify.sh fast
```

将 `.collar-lock.json` 和已确认的安装文件一起纳入版本管理。每个新克隆需单独装配钩子。

## 日常使用

| 目标 | 命令 |
|---|---|
| 结构、规格和外置逻辑检查 | `sh scripts/collar-check.sh` |
| 检查暂存文件的写入范围 | `sh scripts/collar-boundary.sh` |
| 快检、提交、发布验证 | `sh scripts/collar-verify.sh fast`，或选择 commit、release |
| 查看规格、在途变更和缺口 | `sh scripts/collar-status.sh --json` |
| 创建功能 | `sh scripts/collar-new.sh feature docs/specs/chat history` |
| 查看外置逻辑说明 | `sh scripts/collar-anchors.sh --json` |

[规格指南](docs/specs/README.md)说明何时使用并行变更、怎样预览合并。[运行指南](docs/runbook/README.md)提供验收证据、故障排查和中断恢复等规则。

## 扩展与升级

在已安装的项目根目录指定可信模板目录，或 Git 地址加 `--ref` 指定已审阅的版本。默认只预览。建议固定提交以确保预览与应用使用相同内容。

```sh
sh scripts/collar-doctor.sh --source ../collar-sdd
sh scripts/collar-sync.sh --source ../collar-sdd --with wiki
sh scripts/collar-sync.sh --source ../collar-sdd --with wiki --yes
```

初始化和升级均可重复指定 `--with`，支持 [changelog、wiki、vendor、proposal、sunset](extensions/README.md)。已有选择会保留。

- [文件清单](scripts/collar/files.txt)中 seed 文件只在首次缺失时创建。项目自己的入口、配置和通用约定由项目维护。
- 受管文件逐项比较安装时摘要。未登记的同名文件不能覆盖。受管文件有本地改动时，核对后逐项指定 `--keep 相对路径` 保留本地，或用 `--replace 相对路径` 确认替换。
- 上游移除的文件默认保留。仅允许用 `--remove 相对路径` 删除已登记且内容未变的文件。存在未处理的冲突时不写入。
- 升级后执行健康检查和项目验证。初始化不会重置安装基线，不能代替同步。

## 从旧版切换

新版采用独立配置和安装协议，不兼容旧版。建议先在空目录预览完整安装，盘点旧脚本和项目定制，人工迁移项目规则并处理同名文件，再从新模板目录初始化。切勿使用旧版同步或清理命令。详见[变更记录](CHANGELOG.md)。

[参与贡献](CONTRIBUTING.md) · [MIT](LICENSE)
