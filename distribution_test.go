package collar

import (
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestDistribution(t *testing.T) {
	files, err := projectFiles()
	if err != nil {
		t.Fatal(err)
	}
	source := map[string][]byte{}
	for n := range files {
		if !regular(n) || strings.HasPrefix(n, "starter/") {
			continue
		}
		source[n] = nil
		if strings.HasSuffix(n, ".md") {
			data, e := os.ReadFile(n)
			if e != nil {
				t.Fatal(e)
			}
			source[n] = data
		}
	}
	validateLinks(t, source)
	for _, x := range [][]string{nil, extensions} {
		layout := map[string][]byte{}
		for n, a := range assets() {
			if a.group != "seed" && a.group != "core" && !slices.Contains(extensions, a.group) {
				t.Errorf("unknown template group %s", a.group)
			}
			if enabled(a, baseline{Extensions: x}) {
				layout[n] = a.data
			}
		}
		validateLinks(t, layout)
	}
	for _, name := range []string{"scripts/hooks/pre-commit", "scripts/hooks/pre-push"} {
		st, e := os.Stat(name)
		if e != nil {
			t.Fatal(e)
		}
		if runtime.GOOS != "windows" && st.Mode()&0111 == 0 {
			t.Error(name, "not executable")
		}
	}
}

func validateLinks(t *testing.T, files map[string][]byte) {
	t.Helper()
	for n, data := range files {
		if strings.HasPrefix(n, "docs/specs/_templates/") {
			target := path.Base(n)
			if target == "feature.md" {
				target = "spec.md"
			}
			files["docs/specs/example/feature/"+target] = data
			delete(files, n)
		}
	}
	targets := fileSet{}
	for n := range files {
		for name := n; name != "."; name = path.Dir(name) {
			targets[name] = true
		}
	}
	for n, data := range files {
		for _, link := range links(data) {
			if !targets[path.Join(path.Dir(n), link)] {
				t.Errorf("broken link %s → %s", n, link)
			}
		}
	}
}
