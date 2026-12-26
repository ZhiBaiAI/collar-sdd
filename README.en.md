# Collar SDD

[中文](README.md) · [Contributing](CONTRIBUTING.md)

Collar gives coding agents a project map, lightweight specifications and executable checks. Local fixes require no new documents. Keep confirmed behavior in the feature spec and review shared contracts, permissions and migrations before implementation.

## Install

Run these commands from the template repository with Git, POSIX sh and Python 3.9 or later. Use an environment where Git hooks can import PyYAML 6. Skip git init for existing projects.

```sh
python3 -m pip install -r scripts/collar/requirements.txt
git init ../my-project
sh scripts/collar-init.sh --target ../my-project
sh scripts/collar-init.sh --target ../my-project --yes
```

Review the preview before applying. The installer uses an explicit [manifest](scripts/collar/files.txt). It keeps existing project guides, product skills, scripts and release notes. Add optional modules with repeated `--with` flags for wiki, vendor, changelog, proposal or sunset.

In your project, complete AGENTS.md and configure collar.yaml. Keep the 快速命令 and 知识库导航 headings. Set allowed paths and provide real fast, commit and release jobs using the [configuration example](docs/runbook/testing.md). Unconfigured stages fail. Review commands before executing them.

```sh
cd ../my-project
sh scripts/collar-hooks.sh
sh scripts/collar-doctor.sh
sh scripts/collar-verify.sh fast
```

Keep .collar-lock.json under version control. Install hooks per clone. Existing custom hooks require manual integration. Use `sh scripts/collar-status.sh --json` for a live index and `sh scripts/collar-new.sh feature docs/specs/chat history` to create a feature. [Parallel specs](docs/specs/README.md) require explicit review before merging.

## Update

```sh
sh scripts/collar-sync.sh --source ../collar-sdd
sh scripts/collar-sync.sh --source ../collar-sdd --yes
```

Use a trusted directory or a Git URL with a reviewed commit via `--ref`. Inspect conflicts first. Use `--keep path` to retain local changes or `--replace path` to approve replacement. Upstream removals require `--remove path` and an unchanged managed file. The installer leaves the Git index untouched. Run doctor and verification after updating.

This format is incompatible with older projects. Preview a clean installation separately, review collisions, transfer project settings manually and initialize with the new template. Never invoke old cleanup or sync scripts during the transition.

[MIT license](LICENSE)
