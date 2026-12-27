package collar

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const managed = "docs/runbook/testing.md"

func TestInit(t *testing.T) {
	p := sandbox(t)
	files := []string{"docs/changelog/2026/0.3.4.md", "skills/product/SKILL.md", "scripts/build.sh", "VERSION", "AGENTS.md", "docs/runbook/conventions.md"}
	for _, n := range files {
		p.put(n, "business")
	}
	p.cli("init", "--target", p.root)
	p.absent("collar.yaml")
	p.cli("init", "--yes")
	for _, n := range []string{"docs/wiki", "tests", "scripts/collar", "docs/specs/collar", "cmd", "go.mod", ".git/hooks/pre-commit"} {
		p.absent(n)
	}
	p.report(false, "doctor")
	p.contains(p.cli("init", "--yes"), "无需更新")
	p.cli("init", "--with", "wiki", "--with", "vendor", "--with", "changelog", "--yes")
	p.get(".agents/skills/collar-wiki/SKILL.md")
	for _, n := range files {
		if p.get(n) != "business" {
			t.Fatal(n)
		}
	}
	p.reject("init", "--with", "bad", "--yes")
	p.put("cmd/collar/main.go", "package main")
	p.put("templates.txt", "source")
	p.reject("init", "--yes")
}
func TestInstallConflict(t *testing.T) {
	p := sandbox(t)
	p.put(managed, "owned")
	p.reject("init", "--yes")
	p.absent("AGENTS.md")
	p.absent(lockName)
	if p.get(managed) != "owned" {
		t.Fatal("overwritten")
	}
	p.put(managed, string(assets()[managed].data))
	p.cli("init", "--yes")
	p.put(managed, "custom")
	p.reject("sync", "--replace", managed, "--yes")
	if p.get(managed) != "custom" {
		t.Fatal("claimed unowned file")
	}
	p.must(os.Remove(p.path(lockName)))
	p.reject("sync", "--yes")
	p.reject("verify", "fast")
	p.absent(lockName)
}
func TestSymlink(t *testing.T) {
	p := sandbox(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, p.path(".agents")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	p.reject("init", "--yes")
	p.absent("AGENTS.md")
	files, e := os.ReadDir(outside)
	p.must(e)
	if len(files) > 0 {
		t.Fatal(files)
	}
}
func TestCheckoutLineEndings(t *testing.T) {
	p := projectRepo(t)
	for _, n := range []string{managed, lockName} {
		p.put(n, strings.ReplaceAll(p.get(n), "\n", "\r\n"))
	}
	p.contains(p.cli("sync", "--yes"), "无需更新")
	p.contains(p.get(managed), "\r\n")
}
func TestUpgrade(t *testing.T) {
	p := projectRepo(t)
	p.put("src/business", "keep")
	p.git("add", "src/business")
	index := p.git("ls-files", "--stage")
	const retired = "docs/retired.md"
	const edited = "docs/runbook/reliability.md"
	b, e := readLock(p.root)
	p.must(e)
	b.Version = "0.9.0"
	b.Files[retired] = digest([]byte("old"))
	b.Files[managed] = digest([]byte("prior"))
	data, e := json.Marshal(b)
	p.must(e)
	p.put(retired, "old")
	p.put(managed, "prior")
	p.put(edited, "custom")
	p.put(lockName, string(data))
	p.contains(p.reject("verify", "fast"), "0.9.0")
	p.reject("init", "--yes")
	p.contains(p.reject("sync", "--with", "wiki", "--yes"), "冲突")
	p.contains(p.cli("sync", "--keep", edited), "保留本地")
	args := []string{"sync", "--with", "wiki", "--replace", edited}
	p.contains(p.cli(args...), "上游删除", managed, "新增")
	p.absent("docs/wiki")
	if p.get(edited) != "custom" || p.get(managed) != "prior" || p.get(lockName) != string(data) {
		t.Fatal("preview changed project")
	}
	p.cli(append(args, "--yes")...)
	if p.get(edited) != string(assets()[edited].data) || p.get(managed) != string(assets()[managed].data) {
		t.Fatal("failed to replace")
	}
	p.get(retired)
	p.get("docs/wiki/README.md")
	p.put(retired, "private")
	p.reject("sync", "--remove", retired, "--yes")
	p.put(retired, "old")
	p.cli("sync", "--remove", retired, "--yes")
	p.absent(retired)
	p.report(true, "verify", "fast")
	if p.get("src/business") != "keep" || p.git("ls-files", "--stage") != index {
		t.Fatal("changed project or index")
	}
}
func TestRollback(t *testing.T) {
	p := sandbox(t)
	p.put("spec.md", "original")
	p.put("change.md", "open")
	fault := errors.New("controlled failure")
	err := transact(p.root, []edit{{"spec.md", []byte("original"), []byte("new")}, {"extra", nil, []byte("added")}, {"change.md", []byte("open"), []byte("closed")}}, 0644, func(a, b string) error {
		if b == p.path("change.md") {
			return fault
		}
		return os.Rename(a, b)
	})
	if !errors.Is(err, fault) || p.get("spec.md") != "original" || p.get("change.md") != "open" {
		t.Fatalf("rollback: %v", err)
	}
	p.absent("extra")
}

func TestHooks(t *testing.T) {
	p := projectRepo(t)
	p.cfg.Validation = map[string][]job{"fast": {{Name: "offline", Cmd: "exit 7"}}}
	p.save()
	p.cli("hooks")
	p.cli("hooks", "--check")
	p.report(true, "doctor")
	p.commit("任意标题")
	remote := filepath.Join(t.TempDir(), "remote.git")
	p.git("init", "-q", "--bare", remote)
	p.git("push", "-q", remote, "HEAD:refs/heads/main")
	p.put("src/.env", "sample")
	p.git("add", "-f", "src/.env")
	p.contains(p.run(false, "git", "commit", "-qm", "secret"), ".env")
	p.git("restore", "--staged", "src/.env")
	p.cli("sync", "--with", "commit-msg", "--yes")
	p.reject("hooks", "--check")
	p.cli("hooks")
	p.git("add", lockName)
	p.contains(p.run(false, "git", "commit", "-qm", "invalid"), "提交标题")
	p.git("commit", "-qm", "chore: enable title checks")
	p.cfg.Validation["commit"] = []job{{Name: "reject", Cmd: "exit 9"}}
	p.save()
	p.git("add", "collar.yaml")
	p.contains(p.run(false, "git", "commit", "-qm", "test: failed"), "reject")
	if strings.TrimSpace(p.git("rev-list", "--count", "HEAD")) != "2" {
		t.Fatal("invalid commit accepted")
	}
	if runtime.GOOS != "windows" {
		p.must(os.Chmod(p.path(".git/hooks/pre-commit"), 0644))
		p.reject("hooks", "--check")
		p.report(false, "doctor")
	}
	p.cli("hooks", "--remove")
	for _, n := range hookNames {
		p.absent(".git/hooks/" + n)
	}
}
func TestPreserveCustomHooks(t *testing.T) {
	p := projectRepo(t)
	p.put(".git/hooks/pre-push", "my hook")
	p.reject("hooks")
	p.absent(".git/hooks/pre-commit")
	p.cli("hooks", "--remove")
	if p.get(".git/hooks/pre-push") != "my hook" {
		t.Fatal("removed custom hook")
	}
	p.git("config", "core.hooksPath", "custom")
	p.put("custom/pre-commit", "#!/bin/sh\nexec collar hook pre-commit\n")
	p.must(os.Chmod(p.path("custom/pre-commit"), 0755))
	p.reject("hooks")
	p.contains(strings.Join(p.report(true, "doctor").Notes, " "), "custom")
	p.git("add", "AGENTS.md")
	p.git("commit", "-qm", "custom hook")
}
