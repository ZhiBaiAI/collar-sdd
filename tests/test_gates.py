from project import Project


class Gates(Project):
    def setUp(self):
        super().setUp()
        self.install()
        self.cfg = self.configure()

    def test_invalid_range_and_empty_allowlist(self):
        self.assertFalse(self.report("boundary", "--range", "missing..HEAD", success=False)["ok"])
        self.assertFalse(self.report("boundary", "--range", "worktree", success=False)["ok"])
        self.cfg["boundary"]["allow_write"] = []
        self.save(self.cfg)
        self.write("src/空 格\n名", "demo")
        self.command("git", "add", "src")
        r = self.report("boundary", success=False)
        self.assertEqual(r["checked"], 1)
        self.assertEqual(r["violations"][0]["file"], "src/空 格\n名")

    def test_secret_example_and_lockfile(self):
        boundary = self.cfg["boundary"]
        boundary["allow_write"].extend(["pnpm-lock.yaml", "apps/**"])
        boundary["env_examples"] = ["apps/server/.env.example"]
        self.save(self.cfg)
        for name in ("pnpm-lock.yaml", "apps/server/.env.example", "apps/server/.env.private",
                     "apps/client/.env.example", "apps/client/.env"):
            self.write(name, "sample")
        self.command("git", "add", "-f", "apps", "pnpm-lock.yaml")
        r = self.report("boundary", success=False)
        self.assertEqual({v["file"] for v in r["violations"]},
                         {"apps/server/.env.private", "apps/client/.env.example", "apps/client/.env"})
        boundary["deny_write"].append("apps/server/.env.*")
        self.save(self.cfg)
        self.assertIn("冲突", str(self.report("check", success=False)))

    def test_invalid_configuration(self):
        with (self.root / "collar.yaml").open("a") as out:
            out.write("boundary: {}\n")
        self.assertFalse(self.report("boundary", success=False)["ok"])
        self.cfg["validation"]["commit"][0]["cmd"] = "⟨待填⟩"
        self.save(self.cfg)
        self.cli("check", success=False)

    def test_scope_and_failure_evidence(self):
        self.cfg["validation"]["fast"] = [
            dict(name="web", paths=["src/web/**", "src/contracts/**"], cmd="echo web"),
            dict(name="api", paths=["src/api/**", "src/contracts/**"], cmd="echo api")]
        self.save(self.cfg)
        self.write("src/web/ui.ts", "text")
        r = self.report("verify", "fast")
        self.assertEqual(r["jobs"][0]["stdout"].strip(), "web")
        self.assertIn("跳过", r["jobs"][1]["status"])
        self.write("src/contracts/shared.ts", "shared")
        self.command("git", "add", "src/contracts")
        r = self.report("verify", "fast", "--staged")
        self.assertEqual([j["exit"] for j in r["jobs"]], [0, 0])
        self.cfg["validation"]["release"] = [
            dict(name="build", cmd="echo failed >&2; exit 7"), dict(name="test", cmd="echo skipped")]
        self.save(self.cfg)
        r = self.report("verify", "release", success=False)
        self.assertEqual(r["jobs"][0]["exit"], 7)
        self.assertIn("failed", r["jobs"][0]["stderr"])
        self.assertIn("跳过", r["jobs"][1]["status"])

    def test_external_logic_is_opt_in_and_checked(self):
        self.assertFalse(self.report("anchors")["enabled"])
        self.cfg["anchors"] = ["apps/server/**"]
        self.save(self.cfg)
        self.cli("check", success=False)
        file = self.write("apps/server/entry.ts", "//! name: billing\n//! owner: team\n")
        self.cli("check", success=False)
        file.write_text(file.read_text() + "//! risk: payments\n")
        self.assertEqual(self.report("anchors")["anchors"][0]["name"], "billing")
