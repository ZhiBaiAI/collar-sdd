"""Check links in the source tree and the files a project will actually receive."""
import re
import subprocess
import sys
from pathlib import Path
from urllib.parse import unquote

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts/collar"))

import install
from common import require


def links(files):
    # Templates resolve links at their destination, not inside the source archive.
    files = dict(files)
    for name in list(files):
        if name.startswith("scripts/collar/starter/"):
            del files[name]  # Validated below in both installed layouts.
        elif name.startswith("docs/specs/_templates/"):
            dest = "spec.md" if name.endswith("/feature.md") else Path(name).name
            files[f"docs/specs/example/feature/{dest}"] = files.pop(name)
    for name, data in files.items():
        if not name.endswith(".md"):
            continue
        for url in re.findall(r"\]\(([^)\s]+)\)", data.decode()):
            if ":" in url or url.startswith("#"):
                continue
            target = (ROOT / name).parent / unquote(url.split("#")[0])
            key = str(target.resolve().relative_to(ROOT))
            require(key in files or any(k.startswith(key + "/") for k in files), f"失效链接 {name} → {url}")


source = subprocess.check_output(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
                                 cwd=ROOT).decode().split("\0")
links({p: (ROOT / p).read_bytes() if p.endswith(".md") else b""
       for p in source if (ROOT / p).is_file()})
for modules in ((), install.EXTENSIONS):
    files = install.assets(ROOT, modules)
    links({key: data for key, (data, _) in files.items()})
    for name, (_, mode) in files.items():
        if name.endswith(".sh") or name.startswith("scripts/hooks/"):
            require(mode & 0o111, f"缺少执行权限 {name}")
for script in [*ROOT.glob("scripts/*.sh"), *ROOT.glob("scripts/hooks/*")]:
    subprocess.run(["sh", "-n", script], check=True)
print("文档链接、默认安装、完整安装、脚本语法和执行权限通过")
