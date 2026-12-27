package collar

import (
	"os"
	"strings"
	"testing"
)

const (
	retryDir   = "docs/specs/chat/retry"
	retrySpec  = retryDir + "/spec.md"
	retryPatch = retryDir + "/PATCH-001-retry.md"
)

func retryProject(t *testing.T) *repo {
	p := projectRepo(t)
	p.must(os.CopyFS(p.path(retryDir), os.DirFS("examples/retry")))
	return p
}
func TestNew(t *testing.T) {
	p := retryProject(t)
	const folder = "docs/specs/chat/history"
	p.cli("new", "feature", "docs/specs/chat", "history", "--with-tests")
	p.get(folder + "/tests.md")
	p.reject("new", "proposal", folder, "retry")
	p.cli("sync", "--with", "proposal", "--with", "sunset", "--yes")
	p.cli("new", "proposal", folder, "retry")
	p.cli("new", "sunset", folder, "retire")
	r := p.report(true, "status")
	if len(r.Specs) != 2 || len(r.Pending) != 3 {
		t.Fatal(r.inventory)
	}
	p.contains(p.cli("new", "patch", retryDir, "查询"), "PATCH-002-查询")
	p.reject("new", "feature", "docs/specs/../../src", "oops")
	p.reject("new", "feature", "docs/specs/chat", "history")
}
func TestDeleteFeature(t *testing.T) {
	p := retryProject(t)
	p.commit("base")
	p.git("rm", retryPatch)
	p.contains(p.reject("verify", "commit"), "失效")
	p.git("restore", "--staged", "--worktree", retryPatch)
	p.git("rm", retrySpec)
	p.contains(p.reject("verify", "commit"), "缺少主规格")
	p.git("rm", retryPatch)
	p.cli("verify", "commit")
}
func TestMerge(t *testing.T) {
	p := retryProject(t)
	original := strings.ReplaceAll(strings.Replace(p.get(retrySpec), "- AC-1 ", "- [x] `AC-1` ", 1), "\n", "\r\n")
	p.put(retrySpec, original)
	p.cli("check")
	p.contains(p.cli("converge", retryPatch), "AC-P001-1")
	if p.get(retrySpec) != original {
		t.Fatal("preview changed file")
	}
	p.cli("converge", retryPatch, "--apply")
	merged := p.get(retrySpec)
	p.contains(merged, "AC-P001-1 通过模拟服务", "AC-1 查询重试耗尽", "AC-P001-2 展示任务编号", "\r\n")
	if strings.Contains(merged, "AC-2 ") || len(p.report(true, "status").Pending) != 0 {
		t.Fatal(merged)
	}
	p.cli("converge", retryPatch, "--apply")
	if p.get(retrySpec) != merged {
		t.Fatal("merge repeated")
	}
}
func TestRejectInvalidPatch(t *testing.T) {
	p := retryProject(t)
	spec := p.get(retrySpec)
	prefix, _, _ := strings.Cut(p.get(retryPatch), "### ADDED")
	for _, bad := range []string{"### ADDED\n", "### ADDED\n- AC-8 新项", "### MODIFIED\n- AC-99 缺失",
		"### MODIFIED\n- AC-1 查询超时显示待确认。用模拟超时验证状态。", "### RENAMED\n- FROM: AC-1",
		"### REMOVED\n- AC-1 x\n- AC-1 y", "### ADDED\n- AC-P001-1 添加\n- AC-P001-2"} {
		p.put(retryPatch, prefix+bad)
		p.reject("check")
		p.reject("converge", retryPatch, "--apply")
		if p.get(retrySpec) != spec || p.get(retryPatch) != prefix+bad {
			t.Fatal(bad)
		}
	}
}
func TestEffectiveCriteria(t *testing.T) {
	p := retryProject(t)
	const tests = retryDir + "/tests.md"
	spec := p.get(retrySpec)
	p.put(tests, "AC-1 AC-2 AC-3")
	p.reject("check")
	p.reject("converge", retryPatch, "--apply")
	if p.get(retrySpec) != spec {
		t.Fatal("changed spec")
	}
	p.put(tests, "AC-1 AC-P001-1 AC-P001-2")
	p.cli("check")
	p.put(retryDir+"/PATCH-002-other.md", "| 状态 | 已验证 |\n## 覆盖范围\n[规格](./spec.md)\n### MODIFIED\n- AC-1 新规则\n")
	p.put(retrySpec, "> 生效变更 [PATCH-002-other](./PATCH-002-other.md)\n"+spec)
	p.contains(p.reject("check"), "并行变更")
	p.reject("converge", retryPatch, "--apply")
}
func TestReverseChanges(t *testing.T) {
	p := retryProject(t)
	p.put(retryPatch, `| 状态 | 已验证 |
## 覆盖范围
[规格](./spec.md)
### REMOVED
- AC-3 取消
### ADDED
- AC-P001-1 新增
### MODIFIED
- AC-2 调整
- AC-1 新条件
`)
	p.cli("converge", retryPatch, "--apply")
	merged := p.get(retrySpec)
	p.contains(merged, "AC-P001-1 新增", "AC-2 调整", "AC-1 新条件")
	if strings.Contains(merged, "AC-3 ") {
		t.Fatal(merged)
	}
}
