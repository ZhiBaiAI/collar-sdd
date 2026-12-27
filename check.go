package collar

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type anchor struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Risk  string `json:"risk"`
	Owner string `json:"owner"`
}
type anchorList struct {
	Enabled bool     `json:"enabled"`
	Anchors []anchor `json:"anchors"`
}

var header = regexp.MustCompile(`^ *(?://!|#!|--!) *(name|risk|owner): *(.+)$`)

func anchors(rules patterns, scope fileSet, r *report) *anchorList {
	result := &anchorList{len(rules) > 0, []anchor{}}
	if len(rules) == 0 {
		return result
	}
	if scope["collar.yaml"] {
		scope = nil
	}
	files, err := projectFiles()
	if err != nil {
		r.fail(err)
		return result
	}
	names := files.sorted()
	changed := scope.sorted()
	for _, pattern := range rules {
		ps := patterns{pattern}
		if scope != nil && !slices.ContainsFunc(changed, ps.match) {
			continue
		}
		matched := false
		for _, name := range names {
			if !ps.match(name) {
				continue
			}
			if !regular(name) {
				continue
			}
			matched = true
			if scope != nil && !scope[name] {
				continue
			}
			data, err := read(".", name)
			if err != nil {
				r.fail(err)
				continue
			}
			fields := map[string]string{}
			for i, line := range strings.SplitN(string(data), "\n", 31) {
				if i >= 30 {
					break
				}
				if m := header.FindStringSubmatch(line); m != nil {
					fields[m[1]] = strings.TrimSpace(m[2])
				}
			}
			a := anchor{name, fields["name"], fields["risk"], fields["owner"]}
			if a.Name == "" || a.Risk == "" || a.Owner == "" {
				r.fail(fmt.Errorf("%s 缺少外置逻辑说明 name/risk/owner", name))
			}
			result.Anchors = append(result.Anchors, a)
		}
		if !matched {
			r.fail(fmt.Errorf("外置逻辑路径未命中 %s", pattern))
		}
	}
	return result
}
func regular(name string) bool {
	st, err := os.Lstat(name)
	return err == nil && st.Mode().IsRegular()
}

var codeRE = regexp.MustCompile("(?ms)^ *(?:```|~~~).*?^ *(?:```|~~~) *$|`[^`\\n]*`")
var linkRE = regexp.MustCompile(`\]\(([^)\s]+)\)`)

func links(data []byte) []string {
	var result []string
	for _, m := range linkRE.FindAllStringSubmatch(codeRE.ReplaceAllString(strings.ReplaceAll(string(data), "\r\n", "\n"), ""), -1) {
		u, err := url.Parse(m[1])
		if err == nil && u.Scheme == "" && u.Host == "" && u.Path != "" && !strings.HasPrefix(u.Path, "/") {
			result = append(result, u.Path)
		}
	}
	return result
}
func checkLinks(scope fileSet, r *report) {
	removed := fileSet{}
	for name := range scope {
		if strings.HasSuffix(name, ".md") && !regular(name) {
			removed[name] = true
		}
	}
	files := scope
	if scope == nil || len(removed) > 0 {
		var err error
		files, err = projectFiles()
		if err != nil {
			r.fail(err)
			return
		}
	}
	for _, n := range files.sorted() {
		if !strings.HasSuffix(n, ".md") || strings.HasPrefix(n, "docs/specs/_templates/") || !regular(n) {
			continue
		}
		if n != "AGENTS.md" && !strings.HasPrefix(n, "docs/") && !strings.HasPrefix(n, ".agents/skills/collar-") {
			continue
		}
		data, err := read(".", n)
		if err != nil {
			r.fail(err)
			continue
		}
		for _, link := range links(data) {
			target := path.Join(path.Dir(n), link)
			if !strings.HasSuffix(target, ".md") || !fs.ValidPath(target) || scope != nil && !scope[n] && !removed[target] {
				continue
			}
			if !regular(target) {
				r.fail(fmt.Errorf("失效链接 %s → %s", n, link))
			}
		}
	}
}

func structure(cfg config, b baseline, scope fileSet, r *report) {
	inspect(scope, r)
	checkLinks(scope, r)
	anchors(cfg.Anchors, scope, r)
	if scope != nil {
		return
	}
	all := assets()
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if !enabled(all[name], b) {
			continue
		}
		if _, err := local(".", name); err != nil {
			r.fail(err)
		} else if !regular(name) {
			r.fail(fmt.Errorf("缺少文件 %s", name))
		}
	}
	for name, sha := range b.Files {
		data, err := read(".", name)
		if err != nil {
			r.fail(err)
		} else if digest(data) != sha {
			r.Notes = append(r.Notes, "本地定制，升级前需确认 "+name)
		}
	}
	index, err := read(".", "docs/architecture/README.md")
	if err != nil {
		r.fail(err)
		return
	}
	seen := map[string]bool{}
	adrs, _ := filepath.Glob("docs/architecture/ADR/[0-9][0-9][0-9][0-9]-*.md")
	for _, n := range adrs {
		key := filepath.Base(n)[:4]
		if seen[key] || !strings.Contains(string(index), filepath.Base(n)) {
			r.fail(fmt.Errorf("决策编号重复或索引缺失 %s", n))
		}
		seen[key] = true
	}
}
func doctor(c config, r *report) {
	for _, stage := range stages {
		if len(c.Validation[stage]) == 0 {
			r.Notes = append(r.Notes, "未配置验证阶段 "+stage)
		}
	}
	if strings.Contains(c.Project, "⟨") {
		r.fail(errors.New("请填写项目名"))
	}
	if data, err := read(".", "AGENTS.md"); err == nil && strings.Contains(string(data), "⟨") {
		r.Notes = append(r.Notes, "请核对项目入口的占位内容")
	}
	files, err := projectFiles()
	if err != nil {
		r.fail(err)
		return
	}
	names := files.sorted()
	for _, jobs := range c.Validation {
		for _, j := range jobs {
			for _, p := range j.Paths {
				if !slices.ContainsFunc(names, patterns{p}.match) {
					r.Notes = append(r.Notes, j.Name+" 未匹配项目文件 "+p)
				}
			}
		}
	}
	for _, n := range names {
		if ok, _ := path.Match("skills/collar-*/SKILL.md", n); ok {
			r.fail(fmt.Errorf("开发技能与产品技能混放 %s", n))
		}
	}
	checkHooks(r)
}
