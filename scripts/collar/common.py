import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

if sys.version_info < (3, 9):
    raise SystemExit("需要 Python 3.9 或更高版本")

try:
    import yaml
except ImportError:
    raise SystemExit("缺少 PyYAML 6，请执行 python3 -m pip install -r scripts/collar/requirements.txt")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def git(*args, cwd="."):
    result = subprocess.run(["git", *args], cwd=cwd, capture_output=True)
    require(result.returncode == 0, result.stderr.decode(errors="replace").strip() or "Git 查询失败")
    return result.stdout


def local(root, name):
    path = Path(name)
    require(name and str(path) == name and not path.is_absolute() and
            not any(p.lower() in ("..", ".git") for p in path.parts) and "\\" not in name,
            f"非法路径 {name}")
    for part in path.parts:
        root = root / part
        require(not root.is_symlink(), f"路径包含软链 {root}")
    return root


def replace_files(changes):
    """Stage all content before replacing anything. Roll back completed writes on I/O errors."""
    pending = {}
    backups = {}
    try:
        for path, value in changes.items():
            path.parent.mkdir(parents=True, exist_ok=True)
            require(not path.is_symlink() and (not path.exists() or path.is_file()), f"无法写入 {path}")
            if value is not None:
                data, mode = value
                with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as temp:
                    pending[path] = Path(temp.name)
                    temp.write(data)
                pending[path].chmod(mode)
        for path, value in changes.items():
            if path.exists():
                with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as backup:
                    bak = Path(backup.name)
                try:
                    path.replace(bak)
                except OSError:
                    bak.unlink()
                    raise
                backups[path] = bak
            else:
                backups[path] = None
            if value is not None:
                pending[path].replace(path)
    except BaseException:
        for path, bak in reversed(list(backups.items())):
            if bak:
                bak.replace(path)
            else:
                path.unlink(missing_ok=True)
        raise
    finally:
        for temp in pending.values():
            temp.unlink(missing_ok=True)
    for bak in backups.values():
        if bak:
            bak.unlink()


class ConfigLoader(yaml.SafeLoader):
    def construct_mapping(self, node, deep=False):
        keys = [k.value for k, _ in node.value if isinstance(k, yaml.ScalarNode)]
        require(len(keys) == len(set(keys)) == len(node.value), f"重复或无效配置项，行 {node.start_mark.line+1}")
        return super().construct_mapping(node, deep)


def matches(path, pattern):
    # A single * stays within one path segment. A final /** includes all descendants.
    expr = re.escape(pattern).replace(r"\*\*", ".*").replace(r"\*", "[^/]*")
    return re.fullmatch(expr, path, re.DOTALL) is not None


def patterns(values):
    require(isinstance(values, list), f"路径应为列表 {values}")
    for value in values:
        if value == "**":
            continue
        require(isinstance(value, str) and value.strip() == value and value and
                not value.startswith("/") and not set(value.split("/")) & {"..", ".", ""} and
                not re.search(r"[?\[\]\\⟨⟩]", value) and "**" not in value.removesuffix("/**"), f"无效路径规则 {value}")


STAGES = ("fast", "commit", "release")


def config():
    cfg = yaml.load(Path("collar.yaml").read_text(), Loader=ConfigLoader)
    require(isinstance(cfg, dict) and set(cfg) == {"project", "boundary", "anchors", "validation"},
            "collar.yaml 须声明 project、boundary、anchors 和 validation")
    require(isinstance(cfg["project"], str) and cfg["project"].strip(), "缺少项目名")
    boundary = cfg["boundary"]
    require(isinstance(boundary, dict) and set(boundary) == {"allow_write", "deny_write", "env_examples"},
            "写入边界字段缺失或未知")
    for values in boundary.values():
        patterns(values)
    allow, deny = boundary["allow_write"], boundary["deny_write"]
    for example in boundary["env_examples"]:
        require("*" not in example and Path(example).name == ".env.example", f"示例路径必须精确 {example}")
        require(any(matches(example, a) for a in allow), f"示例不在允许范围 {example}")
    for a in allow + boundary["env_examples"]:
        require(not any(d == a or matches(a, d) for d in deny), f"允许和禁止规则冲突 {a}")
        if "*" not in a:
            require(not violation(a, boundary), f"路径与保护规则冲突 {a}")
    patterns(cfg["anchors"])
    gates = cfg["validation"]
    require(isinstance(gates, dict) and set(gates) == set(STAGES), "验证需声明 fast、commit、release")
    for stage, jobs in gates.items():
        require(isinstance(jobs, list), f"{stage} 应为列表")
        seen = set()
        for job in jobs:
            require(isinstance(job, dict) and {"name", "cmd"} <= set(job) <= {"name", "cmd", "paths"}
                    and all(isinstance(job[k], str) and job[k].strip() for k in ("name", "cmd")),
                    f"无效验证项 {job}")
            require(job["name"] not in seen and "⟨" not in job["cmd"], f"重复或未配置 {job['name']}")
            seen.add(job["name"])
            if "paths" in job:
                patterns(job["paths"])
                require(job["paths"] and stage != "release", f"{stage} 路径无效，release 始终全量")
    return cfg


def violation(path, rules):
    parts = Path(path).parts
    if any(p.lower() == ".git" for p in parts):
        return "Git 内部文件"
    if any(p.lower() == ".env" or p.lower().startswith(".env.") for p in parts):
        if path not in rules["env_examples"]:
            return "环境配置"
    if any(matches(path, p) for p in rules["deny_write"]):
        return "deny_write"
    if not any(matches(path, p) for p in rules["allow_write"]):
        return "outside_allow_write"
    return None


def revision(ref):
    return git("rev-parse", "--verify", "--end-of-options", ref + "^{commit}").decode().strip()


def changed(scope, include_deleted=False):
    args = ["diff", "--name-only", "--no-renames", "-z"]
    if not include_deleted:
        args.append("--diff-filter=ACMRT")
    if scope == "staged":
        args.append("--cached")
    elif scope == "worktree":
        if git("rev-parse", "--revs-only", "HEAD").strip():
            args.append("HEAD")
        else:
            args.append("--cached")
    elif scope == "all":
        return set(os.fsdecode(git("ls-files", "-z")).split("\0")) - {""}
    else:
        match = re.fullmatch(r"([^.\s-]\S*?)(\.{2,3})([^.\s-]\S*)", scope)
        require(match, "需要有效的 Git 区间 A..B 或 A...B")
        a, separator, b = match.groups()
        args.append(revision(a) + separator + revision(b))
    files = git(*args, "--")
    if scope == "worktree":
        # HEAD alone misses staged changes reverted only in the working copy.
        files += git("diff", "--cached", "--name-only", "--no-renames", "-z",
                     *(["--diff-filter=ACMRT"] if not include_deleted else []), "--")
        files += git("ls-files", "-z", "--others", "--exclude-standard")
    return set(os.fsdecode(files).split("\0")) - {""}
