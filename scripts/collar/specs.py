import difflib
import re
from datetime import date
from pathlib import Path

from common import local, replace_files, require

ROOT = Path("docs/specs")
AC = r"AC-(?:P\d{3}-)?[1-9]\d*"
ITEM = re.compile(rf"^- (?:\[[ xX]\] )?(`?)({AC})\1\s+(.+)$")
PATCH = re.compile(r"PATCH-(\d{3})-(.+)\.md")
CLOSED = {"已收敛", "已废弃"}


def field(text, name):
    values = re.findall(rf"^\| *{name} *\| *([^|\n]+)\|", text, re.M)
    require(len(values) < 2, f"重复字段 {name}")
    return values[0].strip() if values else ""


def criteria(text):
    lines = text.splitlines()
    positions = {}
    inside = False
    for i, line in enumerate(lines):
        if line.startswith("## "):
            inside = bool(re.match(r"## (?:\d+[.、] *)?验收标准", line))
        if inside:
            match = ITEM.fullmatch(line)
            if match:
                key = match[2]
                require(key not in positions, f"重复验收项 {key}")
                positions[key] = i
            elif re.match(r"^\s*[-*] .*?AC-", line):
                raise ValueError(f"无法识别验收项，行 {i+1}")
    require(positions, "缺少可识别的验收标准")
    return positions


def operations(text, number):
    section = pending = None
    used = set()
    sections = set()
    result = []
    count = 0
    for i, line in enumerate(text.splitlines() + ["## End"], 1):
        line = line.rstrip()
        if line.startswith(("## ", "### ")):
            require(not pending and (not section or count), f"空章节或缺少 TO，行 {i}")
            section = None
            if line.startswith("### "):
                section = line[4:]
                require(section in {"ADDED", "MODIFIED", "REMOVED", "RENAMED"}
                        and section not in sections, f"重复或未知变更章节 {section}")
                sections.add(section)
                count = 0
            continue
        if not line:
            continue
        if not section:
            require(not re.match(r"^\s*[-*] (?:\[.\] )?`?(AC-|FROM:|TO:)", line),
                    f"变更条目缺少对应章节，行 {i}")
            continue
        if section == "RENAMED":
            pair = re.fullmatch(rf"- (FROM|TO): *(`?)({AC})\2", line)
            require(pair and pair[1] == ("TO" if pending else "FROM"), f"FROM/TO 不成对，行 {i}")
            key = pair[3]
        else:
            match = ITEM.fullmatch(line)
            require(match and "⟨" not in line, f"无法识别变更，行 {i}")
            key = match[2]
        require(key not in used, f"变更重复引用 {key}")
        used.add(key)
        if section == "ADDED" or pending:
            require(key.startswith(f"AC-P{number}-"), f"新增编号必须属于 PATCH-{number}，见 {key}")
        if section == "RENAMED":
            if not pending:
                pending = key
                continue
            result.append((section, pending, key))
            pending = None
        else:
            result.append((section, key, match[3].strip()))
        count += 1
    require(result, "无可执行的验收标准变更")
    return result


def plan(path, spec, patch, changes):
    require("覆盖范围" in patch and re.search(r"\]\((?:\./)?spec\.md\)", patch), "缺少覆盖范围或主规格链接")
    pointer = f"> 生效变更 [{path.stem}](./{path.name})"
    lines = spec.splitlines()
    require(lines.count(pointer) == 1, f"主规格需要独立一行 {pointer}")
    positions = criteria(spec)
    expected = {k: ITEM.fullmatch(lines[i])[3] for k, i in positions.items()}
    additions = []
    last = max(positions.values())
    for kind, key, value in changes:
        if kind == "ADDED":
            require(key not in expected, f"编号已存在 {key}")
            additions.append(f"- {key} {value}")
            expected[key] = value
            continue
        require(key in positions, f"不存在验收项 {key}")
        i = positions[key]
        next_line = next((line for line in lines[i+1:] if line and line.strip()), "")
        require(not next_line or next_line.startswith(("#", "> 生效变更 ")) or ITEM.fullmatch(next_line),
                f"{key} 有附属说明，请先整理成独立条目")
        old = expected.pop(key)
        if kind == "REMOVED":
            lines[i] = None
        elif kind == "RENAMED":
            require(value not in expected, f"编号已存在 {value}")
            lines[i] = lines[i].replace(key, value, 1)
            expected[value] = old
        else:
            require(old != value, f"{key} 没有实际变化")
            lines[i] = f"- {key} {value}"
            expected[key] = value
    lines[last+1:last+1] = additions
    merged = "\n".join(line for line in lines if line is not None and line != pointer) + "\n"
    output = merged.splitlines()
    actual = {key: ITEM.fullmatch(output[i])[3] for key, i in criteria(merged).items()}
    require(actual == expected, "部分变更未生效")
    return merged


def test_map(spec_path, text):
    tests = spec_path.with_name("tests.md")
    if tests.exists():
        refs = set(re.findall(rf"\b{AC}(?![0-9-])", tests.read_text()))
        delta = set(criteria(text)) ^ refs
        require(not delta, f"tests.md 编号不一致 {sorted(delta)}")


def converge(name, apply):
    path = local(Path("."), name)
    require(path.is_relative_to(ROOT) and not any(part.startswith("_") for part in path.parts)
            and PATCH.fullmatch(path.name), "请指定生效规格目录中的 PATCH 文件")
    spec_path = local(Path("."), str(path.with_name("spec.md")))
    patch = path.read_text()
    state = field(patch, "状态")
    if state == "已收敛":
        print("已收敛，未重复执行")
        return
    require(state == "已验证", "仅允许合并已验证的变更")
    spec = spec_path.read_text()
    merged = review_feature(spec_path, spec, [], selected=path)
    closed = re.sub(r"^\| *状态 *\| *已验证 *\|", "| 状态 | 已收敛 |", patch, count=1, flags=re.M)
    require(field(closed, "状态") == "已收敛", "无法更新状态")
    updates = {}
    for file, before, after in [(spec_path, spec, merged), (path, patch, closed)]:
        print("".join(difflib.unified_diff(before.splitlines(True), after.splitlines(True),
                                            str(file), str(file))), end="")
        updates[file] = (after.encode(), file.stat().st_mode & 0o777)
    if apply:
        replace_files(updates)
    else:
        print("预览，核对正文与测试后加 --apply 执行")


def index():
    rows = []
    for p in sorted(ROOT.rglob("spec.md")):
        if any(part.startswith("_") for part in p.parts):
            continue
        text = p.read_text()
        rows.append(dict(domain=str(p.parent.parent.relative_to(ROOT)), feature=p.parent.name,
                         owner=field(text, "负责人"), status=field(text, "状态"), path=str(p)))
    return rows


def review_feature(path, spec, notes, selected=None):
    """Check the effective spec, but write only the requested patch on explicit approval."""
    draft = field(spec, "状态") == "草稿"
    if not draft:
        criteria(spec)
        require("⟨" not in spec, "正式规格有未填内容")
    active = {}
    numbers = set()
    touched = set()
    effective = spec
    for p in sorted(path.parent.glob("PATCH-*.md")):
        try:
            match = PATCH.fullmatch(p.name)
            require(match, "文件名应为 PATCH-NNN-名称.md")
            require(match[1] not in numbers, "同目录编号重复")
            numbers.add(match[1])
            patch = p.read_text()
            state = field(patch, "状态")
            if state in CLOSED | {"草稿"}:
                continue
            require(not draft and state in {"实施中", "已验证"}, "主规格尚未确认或变更状态无效")
            require("⟨" not in patch, "生效变更有未填内容")
            changes = operations(patch, match[1])
            keys = {key for _, key, _ in changes} | {v for kind, _, v in changes if kind == "RENAMED"}
            require(not keys & touched, f"并行变更涉及相同验收项 {sorted(keys & touched)}")
            touched.update(keys)
            active[p.name] = plan(p, spec, patch, changes)
            effective = active[p.name] if effective == spec else plan(p, effective, patch, changes)
            start = field(patch, "生效日期")
            if start and (date.today() - date.fromisoformat(start)).days >= 14:
                notes.append(f"{p} 已生效至少 14 天，请评估整合")
        except ValueError as exc:
            raise ValueError(f"{p.name} {exc}") from exc
    if not draft:
        test_map(path, effective)
    for pointer in re.findall(r"^> 生效变更 .*?\(\./(.+?)\)$", spec, re.M):
        require(pointer in active, f"失效的变更链接 {pointer}")
    if len(active) >= 3:
        notes.append(f"{path} 有 {len(active)} 份生效变更，请评估整合")
    if selected:
        require(selected.name in active, "目标变更未生效")
        return active[selected.name]


def inspect():
    issues, notes = [], []
    for row in index():
        path = Path(row["path"])
        try:
            review_feature(path, path.read_text(), notes)
        except ValueError as exc:
            issues.append(f"{path} {exc}")
    for p in ROOT.rglob("PATCH-*.md"):
        if not any(part.startswith("_") for part in p.parts) and not p.with_name("spec.md").is_file():
            issues.append(f"{p} 缺少主规格")
    return issues, notes


def create(args):
    target = local(Path("."), args.directory)
    require(target.is_relative_to(ROOT) and len(target.parts) >= 3 and
            not any(p.startswith(("_", ".")) for p in target.parts), "请选择 docs/specs 下的业务域或功能目录")
    require(re.fullmatch(r"[\w][\w-]*", args.name), "名称限文字、数字、连字符和下划线")
    templates = ROOT / "_templates"
    files = {}
    if args.kind == "feature":
        dest = target / args.name
        require(not dest.exists() and not dest.is_symlink(), f"目录已存在 {dest}")
        files[dest / "spec.md"] = "feature"
        if args.with_tests:
            files[dest / "tests.md"] = "tests"
        number = ""
    else:
        require(not args.with_tests and (target / "spec.md").is_file(), "需要已有功能目录，--with-tests 仅用于 feature")
        prefix = args.kind.upper()
        ids = [int(m[1]) for p in target.glob(f"{prefix}-*.md")
               if (m := re.match(r"\w+-(\d+)-", p.name))]
        number = f"{max(ids, default=0)+1:03d}"
        require(len(number) == 3, "编号已用完")
        files[target / f"{prefix}-{number}-{args.name}.md"] = args.kind
    updates = {}
    for path, key in files.items():
        template = templates / (key + ".md")
        if key in ("proposal", "sunset") and Path("scripts/collar/files.txt").is_file():
            template = Path("extensions") / template.name
        require(template.is_file(), f"请启用 {key} 扩展")
        text = template.read_text().replace("{name}", args.name).replace("{NNN}", number)
        updates[path] = text.encode(), 0o644
    replace_files(updates)
    for path in updates:
        print(path)
        if args.kind == "patch":
            print(f"生效时在主规格单独注明\n> 生效变更 [{path.stem}](./{path.name})")
