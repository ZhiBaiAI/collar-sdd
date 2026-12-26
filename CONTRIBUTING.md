# 参与贡献

先读 [AGENTS.md](AGENTS.md) 和[分级规则](docs/runbook/commit-gate.md)。运行环境需要 Git、POSIX sh、Python 3.9 以上和 PyYAML 6。

```sh
python3 -m pip install -r scripts/collar/requirements.txt
sh scripts/collar-hooks.sh
sh scripts/collar-doctor.sh
sh scripts/collar-verify.sh fast
sh scripts/collar-verify.sh release
```

安装资产由 [files.txt](scripts/collar/files.txt) 逐文件声明。新增受管内容时同时验证默认安装与完整安装。可能改变文件的回归场景在 tests/ 的临时 Git 仓库中执行。检查项目定制、未跟踪文件、软链和重试行为。仅记录已验证的结果。
