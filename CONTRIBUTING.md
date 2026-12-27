# 参与贡献

先读 [AGENTS.md](AGENTS.md) 和[验证指南](docs/runbook/testing.md)。开发需要 Git 和 Go 1.24+。在本仓库执行以下命令。

```sh
go run ./cmd/collar doctor
go run ./cmd/collar verify fast
go run ./cmd/collar verify release
```

本仓库的开发钩子位于 `scripts/hooks`，直接调用当前源码。仅在确认没有自定义钩子时，按需执行 `git config --local core.hooksPath scripts/hooks`。业务项目使用 `collar hooks`，无需复制开发钩子。

安装资产由 [templates.txt](templates.txt) 逐文件声明。新增文件须包含在 [内置资源](install.go) 中。提交前验证默认安装和完整安装。Go 测试在独立临时 Git 仓库检查业务错误、项目定制、未跟踪文件、软链、提交与升级失败回滚。使用 `go test -count=1 ./...` 强制重新执行。
