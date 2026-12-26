import shutil

from project import Project, ROOT


class Specs(Project):
    def setUp(self):
        super().setUp()
        self.install()
        self.directory = "docs/specs/chat/retry"
        shutil.copytree(ROOT / "examples/retry", self.root / self.directory)
        self.spec = self.root / self.directory / "spec.md"
        self.patch = self.directory + "/PATCH-001-retry.md"

    def test_semantic_paths_and_optional_templates(self):
        self.cli("new", "feature", "docs/specs/chat", "history", "--with-tests")
        folder = "docs/specs/chat/history"
        self.assertTrue((self.root / folder / "tests.md").is_file())
        self.cli("new", "proposal", folder, "retry", success=False)
        self.cli("sync", "--source", ROOT, "--with", "proposal", "--with", "sunset", "--yes")
        self.cli("new", "proposal", folder, "retry")
        self.cli("new", "sunset", folder, "retire")
        r = self.report("status")
        self.assertEqual(len(r["specs"]), 2)
        self.assertEqual(len(r["pending"]), 3)
        self.cli("new", "feature", "docs/specs/../../src", "oops", success=False)

    def test_preview_and_idempotent_merge(self):
        self.spec.write_text(self.spec.read_text().replace("- AC-1 ", "- [x] `AC-1` "))
        original = self.spec.read_bytes()
        self.cli("check")
        self.assertIn("AC-P001-1", self.cli("converge", self.patch))
        self.assertEqual(self.spec.read_bytes(), original)
        self.cli("converge", self.patch, "--apply")
        merged = self.spec.read_text()
        self.assertIn("AC-P001-1 通过模拟服务", merged)
        self.assertIn("AC-1 查询重试耗尽", merged)
        self.assertNotIn("AC-2 ", merged)
        self.assertIn("AC-P001-2 展示任务编号", merged)
        self.assertEqual(self.report("status")["pending"], [])
        self.cli("converge", self.patch, "--apply")
        self.assertEqual(self.spec.read_text(), merged)

    def test_failed_merge_does_not_mark_closed(self):
        original = self.spec.read_bytes()
        patch = self.root / self.patch
        source = patch.read_text()
        for invalid in ("### ADDED\n", "### ADDED\n- AC-8 新项", "### MODIFIED\n- AC-99 缺失",
                        "### MODIFIED\n- AC-1 查询超时显示待确认。用模拟超时验证状态。",
                        "### RENAMED\n- FROM: AC-1", "### REMOVED\n- AC-1 x\n- AC-1 y",
                        "### ADDED\n- AC-P001-1 添加\n- AC-P001-2"):
            patch.write_text(source.split("### ADDED")[0] + invalid)
            self.cli("check", success=False)
            self.cli("converge", self.patch, "--apply", success=False)
            self.assertEqual(self.spec.read_bytes(), original)
            self.assertNotIn("已收敛", patch.read_text())

    def test_effective_test_map_and_overlapping_patches(self):
        tests = self.write(self.directory + "/tests.md", "AC-1 AC-2 AC-3")
        original = self.spec.read_bytes()
        self.cli("check", success=False)
        self.cli("converge", self.patch, "--apply", success=False)
        self.assertEqual(self.spec.read_bytes(), original)
        tests.write_text("AC-1 AC-P001-1 AC-P001-2")
        self.cli("check")
        other = self.directory + "/PATCH-002-other.md"
        self.write(other, "| 状态 | 已验证 |\n## 覆盖范围\n[规格](./spec.md)\n### MODIFIED\n- AC-1 新规则\n")
        self.spec.write_text("> 生效变更 [PATCH-002-other](./PATCH-002-other.md)\n" + self.spec.read_text())
        self.assertIn("并行变更", self.cli("check", success=False))
        self.cli("converge", self.patch, "--apply", success=False)

    def test_reverse_order_modifications_and_removal_of_last_item(self):
        self.write(self.patch, """| 状态 | 已验证 |
## 覆盖范围
[规格](./spec.md)
### REMOVED
- AC-3 取消
### ADDED
- AC-P001-1 新增
### MODIFIED
- AC-2 调整
- AC-1 新条件
""")
        self.cli("converge", self.patch, "--apply")
        self.assertIn("AC-P001-1 新增", self.spec.read_text())
        self.assertNotIn("AC-3 ", self.spec.read_text())
