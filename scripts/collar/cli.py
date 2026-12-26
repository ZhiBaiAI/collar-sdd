import argparse
import json
import subprocess
import sys

import gates
import install
import specs
from common import STAGES, config, require, yaml


def arguments():
    parser = argparse.ArgumentParser()
    commands = parser.add_subparsers(dest="action", required=True)
    for action in ("init", "sync", "doctor", "check", "boundary", "verify", "anchors", "status", "new", "converge"):
        cmd = commands.add_parser(action, prog=f"sh scripts/collar-{action}.sh")
        if action in ("sync", "init", "doctor"):
            cmd.add_argument("--source", required=action == "sync", default="." if action == "init" else None)
            cmd.add_argument("--ref")
        if action in ("init", "sync"):
            cmd.add_argument("--with", choices=install.EXTENSIONS, dest="extensions", action="append", default=[])
            cmd.add_argument("--yes", action="store_true")
            cmd.set_defaults(target=".", replace=[], remove=[], keep=[])
        if action == "init":
            cmd.add_argument("--target", required=True)
        if action == "sync":
            cmd.add_argument("--replace", action="append")
            cmd.add_argument("--remove", action="append")
            cmd.add_argument("--keep", action="append")
        if action in ("doctor", "check", "boundary", "verify", "anchors", "status"):
            cmd.add_argument("--json", action="store_true")
        if action in ("boundary", "verify"):
            group = cmd.add_mutually_exclusive_group()
            group.add_argument("--range", metavar="A..B")
            for scope in ("staged", "worktree", "all"):
                group.add_argument("--" + scope, dest="scope", action="store_const", const=scope)
        if action == "verify":
            cmd.add_argument("stage", choices=STAGES)
        if action == "new":
            cmd.add_argument("kind", choices=("feature", "patch", "sunset", "proposal"))
            cmd.add_argument("directory")
            cmd.add_argument("name")
            cmd.add_argument("--with-tests", action="store_true")
        if action == "converge":
            cmd.add_argument("path")
            cmd.add_argument("--apply", action="store_true")
    return parser.parse_args()


def run(args):
    action = args.action
    if action in ("init", "sync"):
        return install.run(args)
    if action == "new":
        return specs.create(args)
    if action == "converge":
        return specs.converge(args.path, args.apply)
    if action == "status":
        errors, notes = specs.inspect()
        pending = []
        for prefix in ("PATCH", "SUNSET", "PROPOSAL"):
            for path in sorted(specs.ROOT.rglob(f"{prefix}-*.md")):
                state = specs.field(path.read_text(), "状态")
                if state not in specs.CLOSED | {"已归档", "已通过", "已驳回"} and "_archived" not in path.parts:
                    pending.append(f"{path} {state or '缺少状态'}")
        return dict(ok=not errors, specs=specs.index(), pending=pending, notes=notes, errors=errors)
    cfg = config()
    if action in ("boundary", "verify") and args.range is not None:
        require(".." in args.range, "需要有效的 Git 区间 A..B 或 A...B")
        args.scope = args.range
    if action == "boundary":
        return gates.boundary(cfg, args.scope or "staged")
    if action == "verify":
        scope = args.scope or ("staged" if args.stage == "commit" else "worktree")
        return gates.verify(cfg, args.stage, scope, args.json)
    if action == "anchors":
        rows, errors = gates.anchors(cfg)
        return dict(ok=not errors, enabled=bool(cfg["anchors"]), anchors=rows, errors=errors)
    if action == "doctor":
        errors, notes = gates.doctor(cfg, args.source, args.ref)
    else:
        errors, notes = gates.structure(cfg)
    return dict(ok=not errors, notes=notes, errors=errors)


def main():
    args = arguments()
    try:
        report = run(args)
    except (OSError, ValueError, yaml.YAMLError, subprocess.SubprocessError) as exc:
        report = dict(ok=False, errors=[str(exc)])
    if report is None:
        return 0
    if getattr(args, "json", False):
        print(json.dumps(report, ensure_ascii=False))
    else:
        for key, value in report.items():
            if key == "ok":
                continue
            if key == "files":
                print(f"检查范围 {len(value)} 个文件，完整清单见 --json")
            elif isinstance(value, list):
                for item in value:
                    if key == "specs":
                        print(item["path"], item["status"], item["owner"])
                    elif key == "jobs":
                        print(item["status"], item["name"], item["cmd"], f"{item['seconds']}s")
                    else:
                        print(key, item)
            else:
                print(key, value)
        print("通过" if report["ok"] else "失败")
    return 0 if report["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
