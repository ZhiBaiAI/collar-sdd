# Collar SDD

[中文](README.md) · [Contributing](CONTRIBUTING.md)

Collar gives coding agents a project map, lightweight specifications and executable checks. Local fixes require no new documents. Keep confirmed behavior in the feature spec and review shared contracts, permissions and migrations before implementation.

## Install

Put the standalone `collar` executable on PATH alongside Git. To build from source, use Go 1.24+ and run `go install ./cmd/collar` from this repository. Add the Go binary directory to PATH. Check `collar version` before use. Templates are embedded in the executable. Skip git init for existing projects.

```sh
git init ../my-project
collar init --target ../my-project
collar init --target ../my-project --yes
```

Review the preview before applying. The installer uses an explicit [manifest](templates.txt). It keeps existing project guides, product skills, scripts and release notes. Add optional modules with repeated `--with` flags for wiki, vendor, changelog, proposal, sunset or commit-msg.

In your project, complete AGENTS.md and configure collar.yaml. Use your own guide format. Set allowed paths and configure at least one of fast, commit or release using the [configuration example](docs/runbook/testing.md). Unconfigured stages fail. Review commands before executing them.

```sh
cd ../my-project
collar doctor
collar verify fast
```

Keep .collar-lock.json under version control. Optional hooks are installed per clone with `collar hooks`. Existing hooks can invoke `collar hook pre-commit` to validate staged changes and run configured commit jobs. Use `collar status --json` for a live index and `collar new feature docs/specs/chat history` to create a feature. [Parallel specs](docs/specs/README.md) require explicit review before merging.

Document one reproducible user journey in AGENTS.md or link your existing module guide. Follow the [acceptance guide](docs/runbook/testing.md) for readiness, isolated data, failure recovery and cleanup. Use `kind: test` for automated tests and `kind: acceptance` for checks of observable user outcomes. Other jobs default to `check`.

A successful stage may execute zero project commands when all paths are unrelated. Use `--json` to inspect the actual HEAD, dirty state, executed command count, per-kind results and skipped jobs. Path selection does not change the checkout.

## Update

```sh
collar sync
collar sync --yes
```

Verification requires the version recorded in the project lock file. Preview and apply offline with the same target binary. Inspect conflicts first. Use `--keep path` to retain local changes or `--replace path` to approve replacement. Upstream removals require `--remove path` and an unchanged managed file. The installer leaves the Git index untouched. Run doctor and verification after updating.

Older script-based projects require a fresh installation. Back up local changes, preview a clean installation separately and set aside the old lock and managed files before initializing. Preserve project files, review collisions, update links and remove empty stages. Review retained hooks before enabling them. Run `collar hooks` again after enabling the commit-msg extension.

[MIT license](LICENSE)
