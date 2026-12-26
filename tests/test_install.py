import shutil

from project import Project, ROOT


class Install(Project):
    def test_preview_repeated_install_and_extensions(self):
        files = ["docs/changelog/2026/0.3.4.md", "skills/product/SKILL.md", "scripts/build.sh",
                 "VERSION", "AGENTS.md", "docs/runbook/conventions.md"]
        private = [self.write(name, "business") for name in files]
        self.install(apply=False)
        self.assertFalse((self.root / "collar.yaml").exists())
        self.install()
        self.assertFalse((self.root / "docs/wiki").exists())
        self.assertFalse((self.root / "tests").exists())
        self.assertFalse((self.root / "docs/specs/collar").exists())
        self.assertIn("无需更新", self.install())
        self.install("--with", "changelog", "--with", "wiki", "--with", "vendor")
        self.assertTrue((self.root / ".agents/skills/collar-wiki/SKILL.md").is_file())
        self.assertTrue(all(p.read_text() == "business" for p in private))

    def test_no_partial_install_on_collision_or_symlink(self):
        own = self.write("scripts/hooks/pre-commit", "my hook")
        self.install(success=False)
        self.assertFalse((self.root / "AGENTS.md").exists())
        self.assertEqual(own.read_text(), "my hook")
        own.unlink()
        (self.root / ".agents").symlink_to(self.root.parent)
        self.install(success=False)
        self.assertFalse((self.root.parent / "skills").exists())

    def test_hooks_and_doctor(self):
        self.install()
        self.assertFalse(self.report("doctor", success=False)["ok"])
        self.configure()
        self.command("git", "config", "core.hooksPath", "custom")
        self.cli("hooks", success=False)
        self.assertEqual(self.command("git", "config", "core.hooksPath").strip(), "custom")
        self.command("git", "config", "--unset", "core.hooksPath")
        self.cli("hooks")
        self.assertTrue(self.report("doctor", "--source", ROOT)["ok"])
        self.command("git", "add", ".")
        self.command("sh", "scripts/hooks/pre-commit")
        (self.root / "scripts/hooks/commit-msg").chmod(0o644)
        self.cli("hooks", "--check", success=False)

    def test_sync_tracks_only_owned_files_and_requires_explicit_decisions(self):
        self.install()
        src = self.root.parent / "template"
        for directory in ("scripts", ".agents", "docs", "extensions"):
            shutil.copytree(ROOT / directory, src / directory)
        business = self.write("scripts/contract.sh", "keep")
        self.command("git", "add", "scripts/contract.sh")
        before = self.command("git", "ls-files", "--stage")
        edited = self.write("scripts/collar-new.sh", "edited")
        managed = "docs/runbook/testing.md"
        upstream = src / managed
        upstream.write_text("updated")
        new = "scripts/collar-extra.sh"
        (src / new).write_text("new")
        manifest = src / "scripts/collar/files.txt"
        drop = "docs/runbook/reliability.md"
        manifest.write_text(manifest.read_text().replace(f"core {drop} =\n", "") + f"core {new} =\n")
        args = ["sync", "--source", src]
        self.assertIn("冲突", self.cli(*args, "--yes", success=False))
        self.assertEqual(edited.read_text(), "edited")
        self.assertIn("保留本地", self.cli(*args, "--keep", "scripts/collar-new.sh"))
        args.extend(["--replace", "scripts/collar-new.sh"])
        preview = self.cli(*args)
        self.assertIn("上游删除", preview)
        self.assertFalse((self.root / new).exists())
        self.assertNotEqual((self.root / managed).read_text(), "updated")
        self.cli(*args, "--yes")
        self.assertEqual(edited.read_bytes(), (src / "scripts/collar-new.sh").read_bytes())
        self.assertEqual((self.root / managed).read_text(), "updated")
        self.assertTrue((self.root / drop).exists())
        self.cli("sync", "--source", src, "--remove", drop, "--yes")
        self.assertFalse((self.root / drop).exists())
        self.assertEqual((self.root / new).read_text(), "new")
        self.assertEqual(business.read_text(), "keep")
        self.assertEqual(self.command("git", "ls-files", "--stage"), before)

    def test_modified_and_untracked_files_are_never_claimed(self):
        self.install()
        lock = self.root / ".collar-lock.json"
        lock.unlink()
        self.cli("doctor", success=False)
        self.cli("sync", "--source", ROOT, "--yes", success=False)
        self.assertFalse(lock.exists())
        self.write("scripts/collar-new.sh", "project-owned")
        self.install(success=False)
        self.assertEqual((self.root / "scripts/collar-new.sh").read_text(), "project-owned")

    def test_failure_during_replacement_restores_prior_files(self):
        import sys
        from pathlib import Path
        from unittest.mock import patch

        sys.path.insert(0, str(ROOT / "scripts/collar"))
        self.addCleanup(sys.path.pop, 0)
        from common import replace_files

        spec = self.write("spec.md", "existing")
        change = self.write("change.md", "pending")
        replace = Path.replace

        def controlled_replace(source, target):
            if target == change and source.read_bytes() == b"done":
                raise OSError("controlled write failure")
            return replace(source, target)

        with patch.object(Path, "replace", controlled_replace), self.assertRaises(OSError):
            replace_files({spec: (b"updated", 0o644), change: (b"done", 0o644)})
        self.assertEqual(spec.read_text(), "existing")
        self.assertEqual(change.read_text(), "pending")
