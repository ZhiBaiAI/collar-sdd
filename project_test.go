package collar

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "collar-test-")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "collar")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", binary, "./cmd/collar")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err = cmd.Run(); err != nil {
		os.RemoveAll(dir)
		panic(err)
	}
	code := m.Run()
	if err = os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}

type repo struct {
	*testing.T
	root string
	cfg  config
}

func sandbox(t *testing.T) *repo {
	t.Helper()
	p := &repo{T: t, root: filepath.Join(t.TempDir(), "项目 space")}
	p.must(os.Mkdir(p.root, 0755))
	p.git("init", "-q")
	p.git("config", "user.name", "Test")
	p.git("config", "user.email", "test@example.org")
	p.git("config", "core.autocrlf", "false")
	return p
}

func projectRepo(t *testing.T) *repo {
	t.Helper()
	p := sandbox(t)
	p.cli("init", "--yes")
	p.must(yaml.Unmarshal([]byte(p.get("collar.yaml")), &p.cfg))
	p.cfg.Project = "Demo"
	for _, s := range stages {
		p.cfg.Validation[s] = []job{{Name: "check", Cmd: "echo ok"}}
	}
	p.save()
	p.put("AGENTS.md", "# Demo\n[说明](docs/README.md)\n")
	return p
}
func (p *repo) must(err error) {
	p.Helper()
	if err != nil {
		p.Fatal(err)
	}
}
func (p *repo) path(n string) string { return filepath.Join(p.root, filepath.FromSlash(n)) }
func (p *repo) put(n, s string) {
	p.Helper()
	p.must(os.MkdirAll(filepath.Dir(p.path(n)), 0755))
	p.must(os.WriteFile(p.path(n), []byte(s), 0644))
}
func (p *repo) get(n string) string {
	p.Helper()
	b, e := os.ReadFile(p.path(n))
	p.must(e)
	return string(b)
}
func (p *repo) absent(n string) {
	p.Helper()
	if _, e := os.Lstat(p.path(n)); !errors.Is(e, os.ErrNotExist) {
		p.Fatalf("expected absent: %s, error %v", n, e)
	}
}
func (p *repo) save() {
	p.Helper()
	b, e := yaml.Marshal(p.cfg)
	p.must(e)
	p.put("collar.yaml", string(b))
}
func (p *repo) run(ok bool, bin string, args ...string) string {
	p.Helper()
	c := exec.Command(bin, args...)
	c.Dir = p.root
	// A test invoked from a real commit hook must never inherit its index or object store.
	for _, v := range os.Environ() {
		k := strings.ToUpper(strings.SplitN(v, "=", 2)[0])
		if !strings.HasPrefix(k, "GIT_") && k != "PATH" {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "PATH="+filepath.Dir(binary)+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := c.CombinedOutput()
	var exit *exec.ExitError
	if (err == nil) != ok || err != nil && (!errors.As(err, &exit) || exit.ExitCode() < 1 || exit.ExitCode() == 2 && strings.Contains(string(out), "panic:")) {
		p.Fatalf("%s %q: %v\n%s", bin, args, err, out)
	}
	return string(out)
}
func (p *repo) git(args ...string) string    { p.Helper(); return p.run(true, "git", args...) }
func (p *repo) cli(args ...string) string    { p.Helper(); return p.run(true, binary, args...) }
func (p *repo) reject(args ...string) string { p.Helper(); return p.run(false, binary, args...) }
func (p *repo) commit(title string)          { p.Helper(); p.git("add", "."); p.git("commit", "-qm", title) }
func (p *repo) report(ok bool, args ...string) report {
	p.Helper()
	out := p.run(ok, binary, append(args, "--json")...)
	r := report{verification: &verification{}, bounds: &bounds{}, inventory: &inventory{}, anchorList: &anchorList{}}
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.OK != ok || r.Errors == nil || ok != (len(r.Errors) == 0) {
		p.Fatalf("%v: %s", err, out)
	}
	return r
}
func (p *repo) contains(s string, parts ...string) {
	p.Helper()
	for _, part := range parts {
		if !strings.Contains(s, part) {
			p.Fatalf("expected %q in %q", part, s)
		}
	}
}
