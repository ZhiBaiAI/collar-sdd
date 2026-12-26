#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
git rev-parse --git-dir >/dev/null
path=$(git config --get core.hooksPath || :)
case "${1:---install}" in
  --check) [ "$path" = scripts/hooks ] || { echo "未装配 scripts/hooks" >&2; exit 1; } ;;
  --remove)
    [ "$path" = scripts/hooks ] && git config --local --unset core.hooksPath
    exit 0 ;;
  --install)
    case "$path" in ""|scripts/hooks) ;; *) echo "已有钩子路径 ${path}，请手动整合" >&2; exit 1 ;; esac
    if [ -z "$path" ]; then
      for hook in "$(git rev-parse --git-path hooks)"/*; do
        case "$hook" in *.sample) continue ;; esac
        if [ -f "$hook" ] && [ -x "$hook" ]; then echo "已有钩子 ${hook}，请手动整合" >&2; exit 1; fi
      done
    fi ;;
  *) echo "请选择 --install、--check 或 --remove" >&2; exit 2 ;;
esac
for hook in pre-commit commit-msg pre-push post-commit; do
  [ -x "scripts/hooks/$hook" ] || { echo "缺失或不可执行 $hook" >&2; exit 1; }
done
if [ "${1:---install}" = --install ]; then git config --local core.hooksPath scripts/hooks; fi
echo "scripts/hooks 已装配"
