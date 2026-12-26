import hashlib
import json
import re
import tempfile
from contextlib import contextmanager
from pathlib import Path

from common import git, local, replace_files, require

LOCK = ".collar-lock.json"
MANIFEST = "scripts/collar/files.txt"
EXTENSIONS = ("changelog", "wiki", "vendor", "proposal", "sunset")
SEEDS = {"AGENTS.md", "collar.yaml", "docs/architecture/README.md", "docs/specs/README.md",
         "docs/README.md", "docs/runbook/README.md", "docs/runbook/conventions.md"}


def digest(value):
    data, mode = value
    return hashlib.sha256(data + bytes([bool(mode & 0o111)])).hexdigest()


def read_file(path):
    if not path.exists():
        return None
    require(path.is_file(), f"需要普通文件 {path}")
    return path.read_bytes(), path.stat().st_mode & 0o777


def assets(source, enabled):
    result = {}
    for line in local(source, MANIFEST).read_text().splitlines():
        if not line or line.startswith("#"):
            continue
        group, src, dest = line.split()
        require(group in {"core", "seed", *EXTENSIONS}, f"未知清单类别 {group}")
        if group not in ("core", "seed") and group not in enabled:
            continue
        if dest == "=":
            dest = src
        require((group == "seed") == (dest in SEEDS), f"项目文件归属不正确 {dest}")
        require(dest in SEEDS or dest.startswith(("scripts/collar-", "scripts/collar/", "scripts/hooks/",
                "docs/", ".agents/skills/collar-")), f"未授权的模板路径 {dest}")
        value = read_file(local(source, src))
        require(value and dest not in result, f"清单文件缺失或重复 {src}")
        result[dest] = value
    require(SEEDS <= result.keys() and "scripts/collar/cli.py" in result, "模板清单不完整")
    return result


@contextmanager
def source_tree(source, ref):
    if not ref and Path(source).is_dir():
        yield Path(source).resolve()
        return
    require(not source.startswith("-") and not (ref or "").startswith("-"), "无效来源或版本")
    with tempfile.TemporaryDirectory() as tmp:
        git("init", "-q", cwd=tmp)
        git("fetch", "--quiet", "--depth=1", "--no-tags", source if not Path(source).exists()
            else str(Path(source).resolve()), ref or "HEAD", cwd=tmp)
        git("checkout", "--quiet", "--detach", "FETCH_HEAD", cwd=tmp)
        yield Path(tmp)


def load_lock(root):
    path = local(root, LOCK)
    if not path.exists():
        return {"files": {}, "extensions": []}
    data = json.loads(path.read_text())
    require(isinstance(data, dict) and isinstance(data.get("files"), dict)
            and isinstance(data.get("extensions"), list)
            and all(x in EXTENSIONS for x in data["extensions"]), "升级基线损坏")
    for name, sha in data["files"].items():
        require(isinstance(sha, str) and re.fullmatch("[a-f0-9]{64}", sha) and
                name not in SEEDS | {LOCK}, f"非法基线 {name}")
        local(root, name)
    return data


def preview(source, target, extensions=(), replace=(), remove=(), keep=(), init=False):
    root = Path(target).resolve()
    require(source != root, "模板与目标不能相同，请指定独立项目目录")
    require(root.is_dir(), f"请先创建目标目录 {root}")
    old = load_lock(root)
    require(init or (root / LOCK).is_file(), "缺少升级基线，请先从模板执行初始化")
    enabled = sorted(set(old["extensions"]) | set(extensions))
    incoming = assets(source, enabled)
    owned = old["files"].copy()
    changes, events = {}, []
    conflicts = set()
    replacements, removals, retained = set(replace), set(remove), set(keep)
    for name, value in incoming.items():
        path = local(root, name)
        current = read_file(path)
        previous = owned.get(name)
        if name in SEEDS:
            if current is not None:
                if current != value and not init:
                    events.append(("项目自管", name))
                continue
            if not init:
                events.append(("缺少项目文件", name))
                continue
        elif previous and init:
            continue
        elif previous and name in retained:
            events.append(("保留本地", name))
            retained.remove(name)
            continue
        elif current and digest(current) == digest(value):
            if previous:
                owned[name] = digest(value)
            else:
                events.append(("同名自有文件", name))
            continue
        elif previous and current and digest(current) == previous:
            pass
        elif previous or current:
            if name not in replacements:
                conflicts.add(name)
                events.append(("冲突", name))
                continue
            require(previous is not None, f"未登记的项目文件不能覆盖 {name}")
            replacements.remove(name)
        events.append(("修改" if current else "新增", name))
        changes[path] = value
        if name not in SEEDS:
            owned[name] = digest(value)
    if not init:
        for name in sorted(set(owned) - incoming.keys()):
            path = local(root, name)
            current = read_file(path)
            if name in retained:
                retained.remove(name)
                events.append(("保留本地", name))
            elif current and digest(current) != owned[name]:
                events.append(("冲突", name))
                conflicts.add(name)
            elif name in removals:
                require(name.startswith(("scripts/collar-", "scripts/collar/", "scripts/hooks/",
                        "docs/", ".agents/skills/collar-")), f"不能删除 {name}")
                removals.remove(name)
                if current:
                    changes[path] = None
                del owned[name]
                events.append(("删除", name))
            else:
                events.append(("上游删除，保留", name))
    unused = replacements | removals | retained
    require(not unused, f"未匹配的确认项 {sorted(unused)}")
    baseline = {"extensions": enabled, "files": owned}
    if baseline != old:
        changes[root / LOCK] = (json.dumps(baseline, indent=2, sort_keys=True, ensure_ascii=False)
                                + "\n").encode(), 0o644
    return changes, events, conflicts


def run(args):
    init = args.action == "init"
    with source_tree(args.source, args.ref) as source:
        changes, events, conflicts = preview(source, args.target, args.extensions,
                                            args.replace, args.remove, args.keep, init)
        for event, name in events:
            print(event, name)
        if conflicts:
            raise ValueError("存在冲突，未写入任何文件。请比对来源与本地改动后逐文件确认")
        if not changes:
            print("无需更新")
        elif args.yes:
            replace_files(changes)
            print(f"已更新 {len(changes)} 个文件，暂存区未修改")
            if init:
                print("填写 AGENTS.md 和 collar.yaml，审阅后在项目中执行 sh scripts/collar-hooks.sh")
        else:
            print(f"预览 {len(changes)} 个文件，确认后加 --yes")
