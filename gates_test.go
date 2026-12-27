package collar

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestBoundary(t *testing.T) {
	p := projectRepo(t)
	for _, s := range []string{"missing..HEAD", "worktree", ""} {
		p.report(false, "boundary", "--range", s)
	}
	p.reject("boundary", "--all", "--worktree")
	p.cfg.Boundary.Allow = patterns{}
	p.save()
	name := "src/空 格 名"
	if runtime.GOOS != "windows" {
		name += "\n第二行"
	}
	p.put(name, "demo")
	p.git("add", "src")
	b := p.report(false, "boundary")
	if b.Checked != 1 || len(b.Violations) != 1 || b.Violations[0].File != name {
		t.Fatal(b.bounds)
	}
}
func TestAllIncludesDeletionOnlyForSelection(t *testing.T) {
	p := projectRepo(t)
	p.put("private/old", "obsolete")
	p.commit("base")
	p.report(false, "boundary", "--all")
	p.must(os.Remove(p.path("private/old")))
	r := p.report(true, "verify", "fast", "--all")
	if !slices.Contains(r.Files, "private/old") {
		t.Fatal(r.Files)
	}
}

func TestSecrets(t *testing.T) {
	p := projectRepo(t)
	b := &p.cfg.Boundary
	b.Allow = append(b.Allow, "pnpm-lock.yaml", "apps/**")
	b.Examples = patterns{"apps/server/.env.example"}
	p.save()
	bad := []string{"apps/client/.env", "apps/client/.env.example", "apps/server/.env.private"}
	for _, n := range append(bad, "pnpm-lock.yaml", "apps/server/.env.example") {
		p.put(n, "demo")
	}
	p.git("add", "-f", "apps", "pnpm-lock.yaml")
	r := p.report(false, "boundary")
	var got []string
	for _, v := range r.Violations {
		got = append(got, v.File)
	}
	if !slices.Equal(got, bad) {
		t.Fatal(got)
	}
	b.Deny = patterns{"apps/server/.env.*"}
	p.save()
	p.contains(p.reject("check"), "冲突")
}
func TestInvalidConfig(t *testing.T) {
	p := projectRepo(t)
	src := p.get("collar.yaml")
	for _, bad := range []string{"boundary: {}\n", "typo: key\n", "---\nproject: second\n"} {
		p.put("collar.yaml", src+bad)
		p.report(false, "boundary")
	}
	for _, bad := range []map[string][]job{
		{}, {"fast": {}}, {"typo": {{Name: "cmd", Cmd: "echo ok"}}}, {"commit": {{Name: "cmd", Cmd: "⟨待填⟩"}}}, {"commit": {{Name: "cmd", Cmd: "echo ok", Kind: "typo"}}}, {"release": {{Name: "test", Cmd: "echo ok", Paths: patterns{"src/**"}}}},
	} {
		p.cfg.Validation = bad
		p.save()
		p.report(false, "doctor")
	}
}
func TestOptionalStages(t *testing.T) {
	p := projectRepo(t)
	delete(p.cfg.Validation, "commit")
	delete(p.cfg.Validation, "release")
	p.save()
	if p.report(true, "verify", "fast").Executed != 1 {
		t.Fatal("fast skipped")
	}
	for _, stage := range []string{"commit", "release"} {
		r := p.report(false, "verify", stage)
		if r.Executed != 0 {
			t.Fatal(r.Jobs)
		}
		p.contains(strings.Join(r.Errors, " "), stage)
	}
}
func TestLocalAndFull(t *testing.T) {
	p := projectRepo(t)
	const spec = "docs/specs/orders/price/spec.md"
	p.put(spec, "## 验收标准\n- AC-1 价格\n- AC-1 数量")
	p.put("src/other", "demo")
	p.git("add", "src")
	p.report(true, "verify", "fast", "--staged")
	if p.report(true, "verify", "commit").Executed != 1 {
		t.Fatal("commit skipped")
	}
	for _, args := range [][]string{{"verify", "fast"}, {"verify", "release", "--staged"}} {
		r := p.report(false, args...)
		p.contains(strings.Join(r.Errors, " "), "AC-1")
		if r.Executed != 0 {
			t.Fatal(r.Jobs)
		}
	}
	p.put(spec, "## 验收标准\n- AC-1 价格")
	p.put("docs/guide.md", "[对照](missing.md)")
	p.report(true, "verify", "commit")
	p.contains(p.reject("verify", "fast"), "missing.md")
	p.contains(p.reject("verify", "release", "--staged"), "missing.md")
	p.put("docs/guide.md", "`[示例](missing.md)`")
	p.cli("verify", "release")
	p.must(os.Remove(p.path(".agents/skills/collar-specs/SKILL.md")))
	p.cli("verify", "fast")
	p.contains(p.reject("verify", "release"), "collar-specs")
}
func TestRename(t *testing.T) {
	p := projectRepo(t)
	p.put("docs/topic.md", "content")
	p.put("docs/index.md", "[主题](topic.md#section) [已知缺失](legacy.md)")
	p.commit("base")
	p.git("mv", "docs/topic.md", "docs/renamed.md")
	r := p.report(false, "verify", "commit")
	if len(r.Errors) != 1 || !slices.Equal(r.Files, []string{"docs/renamed.md", "docs/topic.md"}) {
		t.Fatal(r.Errors, r.Files)
	}
	p.contains(r.Errors[0], "topic.md")
	p.git("mv", "docs/renamed.md", "private.md")
	b := p.report(false, "boundary")
	if b.Checked != 1 || b.Violations[0].File != "private.md" {
		t.Fatal(b.bounds)
	}
}
func TestRange(t *testing.T) {
	p := projectRepo(t)
	p.cfg.Validation["commit"] = []job{{Name: "api", Kind: "test", Paths: patterns{"src/**"}, Cmd: "exit 9"}}
	p.save()
	p.commit("base")
	p.put("docs/guide.md", "guide")
	p.commit("docs: guide")
	p.put("src/app", "new")
	p.commit("feat!: code")
	args := []string{"verify", "commit", "--range", "HEAD~2..HEAD~1"}
	r := p.report(true, args...)
	if !slices.Equal(r.Files, []string{"docs/guide.md"}) || r.Revision != strings.TrimSpace(p.git("rev-parse", "HEAD")) || r.Dirty || r.Executed != 0 || !r.PreflightOK || *r.Summary["test"] != (counts{Skipped: 1}) {
		t.Fatal(r.verification)
	}
	p.contains(p.cli(args...), "执行 0 项")
	p.put("src/app", "local")
	if !p.report(true, args...).Dirty {
		t.Fatal("unstaged change")
	}
	p.git("add", "src")
	if !p.report(true, args...).Dirty {
		t.Fatal("staged change")
	}
	p.contains(p.cli("changelog", "HEAD~2...HEAD"), "破坏性变更", "feat!: code", "docs: guide")
	p.reject("changelog", "--since", "invalid")
}
func TestBlockedAcceptance(t *testing.T) {
	p := projectRepo(t)
	p.cfg.Validation["release"] = []job{{Name: "cli", Kind: "acceptance", Cmd: "echo ok > result"}}
	p.save()
	p.put("private/file", "outside")
	r := p.report(false, "verify", "release")
	if r.PreflightOK || *r.Summary["acceptance"] != (counts{Skipped: 1}) {
		t.Fatal(r.verification)
	}
	p.absent("result")
}
func TestSelectionAndFailure(t *testing.T) {
	p := projectRepo(t)
	p.cfg.Validation["fast"] = []job{{Name: "web", Cmd: "echo web", Paths: patterns{"src/web/**", "src/shared/**"}}, {Name: "api", Cmd: "echo api", Paths: patterns{"src/api/**", "src/shared/**"}}}
	p.save()
	p.put("src/web/ui.ts", "text")
	r := p.report(true, "verify", "fast")
	if r.Executed != 1 || strings.TrimSpace(r.Jobs[0].Stdout) != "web" || r.Jobs[1].Exit != nil {
		t.Fatal(r.verification)
	}
	p.put("src/shared/shared.ts", "shared")
	p.git("add", "src/shared")
	r = p.report(true, "verify", "fast", "--staged")
	if r.Executed != 2 || *r.Jobs[0].Exit != 0 || *r.Jobs[1].Exit != 0 {
		t.Fatal(r.verification)
	}
	p.cfg.Validation["release"] = []job{{Name: "build", Cmd: "echo failed >&2 && exit 7"}, {Name: "test", Kind: "test", Cmd: "echo skipped"}}
	p.save()
	r = p.report(false, "verify", "release")
	if !r.PreflightOK || r.Executed != 1 || r.Summary["check"].Failed != 1 || r.Summary["test"].Skipped != 1 || *r.Jobs[0].Exit != 7 {
		t.Fatal(r.verification)
	}
	p.contains(r.Jobs[0].Stderr, "failed")
	p.contains(r.Jobs[1].Status, "跳过")
}
func TestAnchors(t *testing.T) {
	p := projectRepo(t)
	if p.report(true, "anchors").Enabled {
		t.Fatal("unexpected anchors")
	}
	p.cfg.Anchors = patterns{"src/server/**"}
	p.save()
	p.reject("check")
	const file = "src/server/entry.ts"
	p.put(file, "//! name: billing\n//! owner: team\n")
	p.reject("check")
	p.put(file, p.get(file)+"//! risk: payments\n")
	if p.report(true, "anchors").Anchors[0].Name != "billing" {
		t.Fatal("missing billing")
	}
	p.put("src/server/legacy.ts", "unrelated")
	p.git("add", file)
	p.cli("verify", "commit")
	p.contains(p.reject("verify", "release", "--staged"), "legacy.ts")
}
