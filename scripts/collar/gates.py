import os
import re
import subprocess
import time
from pathlib import Path

import install
import specs
from common import STAGES, changed, git, matches, violation


def boundary(cfg, scope):
    paths = changed(scope)
    violations = [{"file": path, "rule": reason} for path in sorted(paths)
                  if (reason := violation(path, cfg["boundary"]))]
    return dict(ok=not violations, scope=scope, checked=len(paths), violations=violations)


def anchors(cfg):
    rules = cfg["anchors"]
    result, errors = [], []
    if not rules:
        return result, errors
    paths = changed("all") | changed("worktree")
    for rule in rules:
        selected = sorted(p for p in paths if matches(p, rule) and Path(p).is_file()
                          and not Path(p).is_symlink())
        if not selected:
            errors.append(f"外置逻辑路径未命中 {rule}")
        for p in selected:
            with open(p, encoding="utf-8") as src:
                header = "".join(src.readline() for _ in range(30))
            fields = dict(re.findall(r"(?m)^ *(?://!|#!|--!) *(name|risk|owner): *(.+)$", header))
            if not all(fields.get(k, "").strip() for k in ("name", "risk", "owner")):
                errors.append(f"{p} 缺少外置逻辑说明 name/risk/owner")
            result.append(dict(path=p, **fields))
    return result, errors


def structure(cfg):
    errors, notes = [], []
    for name in ["AGENTS.md", "docs/README.md", "docs/specs/README.md", "docs/architecture/README.md",
                 "docs/runbook/conventions.md", "docs/runbook/commit-gate.md", "scripts/collar-boundary.sh",
                 "scripts/collar-verify.sh", "scripts/collar-check.sh", "scripts/hooks/pre-commit",
                 *[f".agents/skills/collar-{key}/SKILL.md" for key in ("specs", "architecture", "runbook")]]:
        if not Path(name).is_file() or Path(name).is_symlink():
            errors.append(f"核心文件缺失或为软链 {name}")
    if errors:
        return errors, notes
    entry = Path("AGENTS.md").read_text().splitlines()
    for title in ("快速命令", "知识库导航"):
        if not any(line.startswith("## ") and title in line for line in entry):
            errors.append(f"AGENTS.md 缺少 {title}")
    fenced = False
    code = 0
    for line in entry:
        if line.startswith("```"):
            fenced = not fenced
        elif fenced:
            code += 1
    if fenced or code * 2 >= len(entry) or any(len(line) > 400 for line in entry):
        errors.append("AGENTS.md 代码块未闭合、占比过半或存在超过 400 字的行")
    if len(entry) > 150:
        notes.append("AGENTS.md 超过 150 行")
    if Path("docs/runbook/conventions.md").read_text().count("\n- ") > 8:
        notes.append("常驻约定超过 8 条，请评估按需阅读")
    adr_index = Path("docs/architecture/README.md").read_text()
    seen = set()
    for adr in Path("docs/architecture/ADR").glob("[0-9][0-9][0-9][0-9]-*.md"):
        if adr.name[:4] in seen or adr.name not in adr_index:
            errors.append(f"决策编号重复或索引缺失 {adr}")
        seen.add(adr.name[:4])
    for file in [Path("AGENTS.md"), Path("collar.yaml"), *Path(".").glob("README*.md"),
                 *Path("docs").glob("*/README.md"), *Path("docs/runbook").glob("*.md"),
                 *Path(".agents/skills").glob("collar-*/SKILL.md")]:
        if re.search("本次新增|本轮|刚才|上文提到|上次提到|本次调整|本次引入", file.read_text()):
            errors.append(f"现状说明存在会话指代 {file}")
    problems, warnings = specs.inspect()
    errors.extend(problems)
    notes.extend(warnings)
    rows, missing = anchors(cfg)
    errors.extend(missing)
    notes.append(f"外置逻辑检查 {len(rows)} 项" if cfg["anchors"] else "外置逻辑检查未启用")
    return errors, notes


def doctor(cfg, source, ref):
    errors, notes = structure(cfg)
    hooks = subprocess.run(["sh", "scripts/collar-hooks.sh", "--check"], capture_output=True, text=True)
    if hooks.returncode:
        errors.append(hooks.stderr.strip() or "提交钩子不可用")
    if "⟨" in cfg["project"] or (Path("AGENTS.md").is_file() and "⟨" in Path("AGENTS.md").read_text()):
        errors.append("项目入口仍有占位内容")
    for stage in STAGES:
        if not cfg["validation"][stage]:
            errors.append(f"未配置 {stage} 验证")
    paths = changed("all") | changed("worktree")
    for stage in STAGES:
        for job in cfg["validation"][stage]:
            for pattern in job.get("paths", []):
                if not any(matches(p, pattern) for p in paths):
                    notes.append(f"{job['name']} 未匹配项目文件 {pattern}")
    for file in Path("skills").glob("collar-*/SKILL.md"):
        errors.append(f"开发技能与产品技能混放 {file}")
    toc = Path("docs/specs/README.md")
    for link in re.findall(r"\]\(([^):#]+spec\.md)\)", toc.read_text() if toc.is_file() else ""):
        if not (specs.ROOT / link).is_file():
            errors.append(f"失效的规格链接 {link}")
    if Path(install.LOCK).exists():
        lock = install.load_lock(Path("."))
        for name, sha in lock["files"].items():
            current = install.read_file(Path(name))
            if not current:
                errors.append(f"登记文件缺失 {name}")
            elif install.digest(current) != sha:
                notes.append(f"本地定制，升级前需确认 {name}")
    elif not Path(install.MANIFEST).exists():
        errors.append("缺少模板安装基线 .collar-lock.json")
    if source:
        with install.source_tree(source, ref) as template:
            _, events, conflicts = install.preview(template, ".")
            notes.extend(f"{action} {path}" for action, path in events)
            if conflicts:
                errors.append("升级存在冲突")
    else:
        notes.append("未指定 --source，仅检查本地文件")
    return errors, notes


def verify(cfg, stage, scope, quiet):
    started = time.monotonic()
    errors, notes = structure(cfg)
    limits = boundary(cfg, scope)
    if not limits["ok"]:
        errors.extend(f"{v['file']} {v['rule']}" for v in limits["violations"])
    paths = sorted(changed(scope, include_deleted=True))
    version = git("rev-parse", "--revs-only", "HEAD").decode().strip() or "未提交"
    jobs = cfg["validation"][stage]
    if not jobs:
        errors.append(f"尚未配置 {stage} 验证")
    results = []
    for job in jobs:
        row = dict(name=job["name"], cmd=job["cmd"], seconds=0)
        results.append(row)
        if errors:
            row["status"] = "跳过，前置检查失败"
            continue
        if "paths" in job:
            row["matched"] = [p for p in paths if any(matches(p, rule) for rule in job["paths"])]
            if not row["matched"]:
                row["status"] = "跳过，无关联变更"
                continue
        start = time.monotonic()
        if not quiet:
            print(f"执行 {job['name']} · {job['cmd']}", flush=True)
        proc = subprocess.run(["sh", "-c", job["cmd"]], capture_output=quiet, text=True,
                              errors="replace", env=dict(os.environ, COLLAR_SCOPE=scope))
        row.update(status="失败" if proc.returncode else "通过", exit=proc.returncode,
                   seconds=round(time.monotonic()-start, 3))
        if quiet:
            row.update(stdout=proc.stdout, stderr=proc.stderr)
        if proc.returncode:
            errors.append(f"{job['name']} 退出码 {proc.returncode}")
    return dict(ok=not errors, stage=stage, revision=version, scope=scope, files=paths,
                jobs=results, errors=errors, notes=notes, seconds=round(time.monotonic()-started, 3))
