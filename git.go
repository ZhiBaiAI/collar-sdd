package collar

import (
	"fmt"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	data, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("git %s: %w %s", args[0], err, strings.TrimSpace(string(e.Stderr)))
		}
		return "", err
	}
	return string(data), nil
}

var intervalRE = regexp.MustCompile(`^([^.\s-]\S*?)(\.{2,3})([^.\s-]\S*)$`)

func interval(s string) (string, error) {
	m := intervalRE.FindStringSubmatch(s)
	if m == nil {
		return "", fmt.Errorf("需要有效的 Git 区间 A..B 或 A...B")
	}
	for _, i := range []int{1, 3} {
		id, err := git("rev-parse", "--verify", "--end-of-options", m[i]+"^{commit}")
		if err != nil {
			return "", err
		}
		m[i] = strings.TrimSpace(id)
	}
	return m[1] + m[2] + m[3], nil
}

type fileSet map[string]bool

func (s fileSet) sorted() []string {
	if len(s) == 0 {
		return []string{}
	}
	return slices.Sorted(maps.Keys(s))
}
func projectFiles() (fileSet, error) {
	raw, err := git("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	files := fileSet{}
	for name := range strings.SplitSeq(raw, "\x00") {
		if name != "" {
			files[name] = true
		}
	}
	return files, err
}

type changeSet struct {
	files, writes fileSet
	revision      string
	dirty         bool
}

func changes(scope string) (changeSet, error) {
	c := changeSet{files: fileSet{}, writes: fileSet{}}
	head, err := git("rev-parse", "--revs-only", "HEAD")
	if err != nil {
		return c, err
	}
	c.revision = strings.TrimSpace(head)
	if c.revision == "" {
		c.revision = "未提交"
	}
	// NUL-separated records keep whitespace and newlines intact. Splitting renames
	// exposes the removed path to test selection and the new path to write checks.
	raw, err := git("--no-optional-locks", "status", "--porcelain=v1", "--no-renames", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return c, err
	}
	c.dirty = raw != ""
	if scope == "worktree" || scope == "staged" {
		for line := range strings.SplitSeq(raw, "\x00") {
			if len(line) < 4 {
				continue
			}
			x, y, name := line[0], line[1], line[3:]
			if scope == "staged" && (x == ' ' || x == '?') {
				continue
			}
			c.files[name] = true
			if x != ' ' && x != 'D' || scope == "worktree" && y != ' ' && y != 'D' {
				c.writes[name] = true
			}
		}
		return c, nil
	}
	if scope == "all" {
		// The index still lists unstaged deletions. They select jobs but write no content.
		deleted := fileSet{}
		for line := range strings.SplitSeq(raw, "\x00") {
			if len(line) >= 4 && line[1] == 'D' {
				deleted[line[3:]] = true
			}
		}
		raw, err = git("ls-files", "-z")
		for s := range strings.SplitSeq(raw, "\x00") {
			if s != "" {
				c.files[s] = true
				if !deleted[s] {
					c.writes[s] = true
				}
			}
		}
		return c, err
	}
	rev, err := interval(scope)
	if err != nil {
		return c, err
	}
	raw, err = git("diff", "--name-status", "--no-renames", "-z", rev, "--")
	if err != nil {
		return c, err
	}
	parts := strings.Split(raw, "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		name := parts[i+1]
		c.files[name] = true
		if parts[i] != "D" {
			c.writes[name] = true
		}
	}
	return c, nil
}

type violation struct {
	File string `json:"file"`
	Rule string `json:"rule"`
}
type bounds struct {
	Checked    int         `json:"checked"`
	Violations []violation `json:"violations"`
}

func boundary(b rules, c changeSet) *bounds {
	result := &bounds{len(c.writes), []violation{}}
	for _, name := range c.writes.sorted() {
		if why := b.violation(name); why != "" {
			result.Violations = append(result.Violations, violation{name, why})
		}
	}
	return result
}
