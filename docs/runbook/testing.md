# 验证与证据

在项目根执行 `sh scripts/collar-verify.sh fast|commit|release`，三选一。所有阶段检查结构与写入范围。命令由项目在 collar.yaml 的 validation 中声明，执行前须审阅命令。未配置的阶段会失败。

| 阶段 | 默认文件范围 | 验证方式 |
|---|---|---|
| fast | 已暂存、未暂存、未忽略的新文件 | 选择相关检查，适用于开发与复查 |
| commit | 暂存变更 | 选择相关检查，命令读取工作区 |
| release | 当前改动 | 执行全部发布命令，不支持路径过滤 |

可指定 `--range A...B`、`--staged`、`--worktree` 或 `--all`（全部受 Git 管理的文件）。删除与重命名前的路径也参与验证选择，写入限制只检查新增和修改。选择范围不会切换代码版本，复查其他提交时需先确认当前检出版本。项目命令可读取 COLLAR_SCOPE。使用 `--json` 获取 HEAD、范围、关联文件、命令、耗时、退出码和跳过原因。跳过项不代表验证通过。工作区内容改变后原验证证据失效。

每个检查项包含 name、cmd 和可选 paths，匹配任一路径就执行，无路径时始终执行。共享协议同时列入各消费者的检查。生成文件用生成工具的只读校验命令比较结果。业务测试选择交给项目本身。示例配置片段如下。

```yaml
fast:
  - name: 客户端
    paths: [web/**, contracts/**]
    cmd: make test-web-changed
  - name: 服务端
    paths: [server/**, contracts/**]
    cmd: make test-server-changed
commit:
  - name: 生成文件一致性
    cmd: make check-generated
release:
  - name: 完整验证
    cmd: make build && make test
```

写入默认拒绝。boundary.allow_write 列出允许路径，deny_write 优先。单个星号只匹配一层，末尾 /** 包含所有子项。环境文件在所有层级默认受保护。公开示例需同时在允许范围内并在 env_examples 精确声明如 `apps/api/.env.example`。密钥严禁进入示例。依赖锁文件、构建产物由项目配置。检查仅覆盖 Git 变更，不承担运行时权限控制。

## 验收结果

简单功能在交付说明中给出验收项、结果、证据和未验证范围。复杂功能按需建立 tests.md。区分真实服务、模拟服务、离线验证和实机验证。基准变化时，用同一批输出分别按新旧规则计算影响，再用相同口径比较新旧版本。保留比较版本、样本范围与无法验证的条件。
