# Collar SDD

[English](README.en.md) · [开发入口](AGENTS.md) · [变更记录](CHANGELOG.md)

Collar 为使用 AI 编码工具的项目提供开发入口、轻量规格和可执行检查。局部修复无需写文档。行为变化以已确认的主规格为准，架构、权限和计费变更先评审。

## 安装到新项目或已有仓库

Collar 是内置模板的独立命令。使用时准备 Git，将与项目版本一致的 `collar`（Windows 为 `collar.exe`）放入 PATH。项目验证命令所需工具由项目提供。若从源码安装，在本仓库使用 Go 1.24 或更高版本执行 `go install ./cmd/collar`，将 Go 的安装目录加入 PATH。用 `collar version` 核对版本。

在已有目录中预览安装。新建项目时先执行 git init，已有仓库省略这一步。

```sh
git init ../my-project
collar init --target ../my-project
collar init --target ../my-project --yes
```

第一条初始化命令只预览。默认安装规格与验收两项开发技能、核心文档和规格模板。产品技能目录、业务源码、示例、研究资料和模板测试不参与安装。不会修改目标项目 Git 配置或暂存区。

1. 在目标项目填写 AGENTS.md 的业务目标、开发命令和模块职责。按[业务验收指南](docs/runbook/testing.md)说明启动条件和一条可复验的用户流程，或链接项目已有说明。可沿用项目已有的格式和语言。
2. 在 collar.yaml 中填写项目名称、允许写入的路径与至少一个阶段的验证命令。例如在 fast 下填写一条项目已有的测试命令。详见[配置示例](docs/runbook/testing.md)。显式执行未配置的阶段会失败。
3. 审阅项目验证命令后在目标仓库执行以下命令。已有其他钩子时，请保留现有流程并整合验证命令。

```sh
cd ../my-project
collar doctor
collar verify fast
```

将 `.collar-lock.json` 和已确认的安装文件一起纳入版本管理。如需自动检查，可在每个克隆执行 `collar hooks`。内置提交钩子始终检查暂存范围，按需执行 commit 命令。推送前检查全量结构。已有钩子可分别调用 `collar hook pre-commit` 和 `collar hook pre-push`。用 `collar hooks --check` 核对内置钩子，`collar hooks --remove` 仅移除本工具创建且未经修改的钩子。

## 日常使用

| 目标 | 命令 |
|---|---|
| 结构、规格和外置逻辑检查 | `collar check` |
| 检查暂存文件的写入范围 | `collar boundary` |
| 快检、提交、发布验证 | `collar verify fast`，或选择 commit、release |
| 查看规格、在途变更和缺口 | `collar status --json` |
| 创建功能 | `collar new feature docs/specs/chat history` |
| 查看外置逻辑说明 | `collar anchors --json` |

验证摘要分别显示常规检查、自动化测试和业务验收的命令数量。只有路径无关的命令时，阶段可通过并显示执行 0 项。使用 `--json` 查看执行前版本、工作区状态、命令结果和跳过原因。

[规格指南](docs/specs/README.md)说明何时使用并行变更、怎样预览合并。[运行指南](docs/runbook/README.md)提供验收证据、故障排查和中断恢复等规则。

## 扩展与升级

在已安装的项目根目录使用目标版本的命令。同步只读取命令内置的模板，可以离线执行。版本与基线不符时，验证会停止。先核对版本，再用同一个可执行文件预览和应用。

```sh
collar version
collar sync --with wiki
collar sync --with wiki --yes
collar doctor
```

初始化和升级均可重复指定 `--with`，支持 [changelog、wiki、vendor、proposal、sunset、commit-msg](extensions/README.md)。已有选择会保留。选装提交标题检查后，在每个克隆重新执行 `collar hooks`。

- [文件清单](templates.txt)中 seed 文件只在首次缺失时创建。项目自己的入口、配置和通用约定由项目维护。
- 受管文件逐项比较安装时摘要。未登记的同名文件不能覆盖。受管文件有本地改动时，核对后逐项指定 `--keep 相对路径` 保留本地，或用 `--replace 相对路径` 确认替换。
- 上游移除的文件默认保留。仅允许用 `--remove 相对路径` 删除已登记且内容未变的文件。存在未处理的冲突时不写入。
- 升级后执行健康检查和项目验证。初始化不会重置安装基线，不能代替同步。

## 旧版迁移

旧版脚本和基线不能直接用于 Go 版。先保存当前版本和项目定制，在独立空目录初始化一份参照项目，再逐项核对[文件清单](templates.txt)。保留项目自管文件及自有脚本，移出旧基线和旧版受管文件后，在业务项目重新预览并初始化。用保存的版本合并本地定制，检查文档链接及 Git 钩子，删除仅供旧版使用的脚本和依赖。只声明实际使用的验证阶段。完成健康检查和项目验证后再启用钩子。

[参与贡献](CONTRIBUTING.md) · [MIT](LICENSE)
