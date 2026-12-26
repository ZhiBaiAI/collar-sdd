import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]


class Project(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name) / "项目 space"
        self.root.mkdir()
        # Git invokes hooks with its own index and object store. Tests must never use those.
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        self.env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
        self.command("git", "init", "-q")

    def command(self, *args, success=True, cwd=None):
        proc = subprocess.run(args, cwd=cwd or self.root, env=self.env, capture_output=True, text=True)
        self.assertEqual(proc.returncode == 0, success, f"{args}\n{proc.stdout}\n{proc.stderr}")
        return proc.stdout

    def install(self, *options, apply=True, success=True):
        return self.command("sh", "scripts/collar-init.sh", "--target", self.root, *options,
                            *(["--yes"] if apply else []), cwd=ROOT, success=success)

    def cli(self, name, *args, **kwargs):
        return self.command("sh", f"scripts/collar-{name}.sh", *args, **kwargs)

    def report(self, *args, **kwargs):
        return json.loads(self.cli(*args, "--json", **kwargs))

    def write(self, path, data):
        file = self.root / path
        file.parent.mkdir(exist_ok=True, parents=True)
        file.write_text(data)
        return file

    def configure(self):
        cfg = yaml.safe_load((self.root / "collar.yaml").read_text())
        cfg["project"] = "demo"
        for stage in cfg["validation"]:
            cfg["validation"][stage] = [dict(name="check", cmd="test -s AGENTS.md")]
        self.write("AGENTS.md", "# demo\n## 快速命令\n## 知识库导航\n")
        self.save(cfg)
        return cfg

    def save(self, cfg):
        self.write("collar.yaml", yaml.safe_dump(cfg, allow_unicode=True))
