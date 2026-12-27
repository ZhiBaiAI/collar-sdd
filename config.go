package collar

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

var stages = []string{"fast", "commit", "release"}
var kinds = map[string]string{"check": "常规检查", "test": "自动化测试", "acceptance": "业务验收"}

type config struct {
	Project    string
	Boundary   rules
	Anchors    patterns
	Validation map[string][]job
}
type job struct {
	Name  string
	Cmd   string
	Kind  string
	Paths patterns `yaml:"paths,omitempty"`
}
type rules struct {
	Allow    patterns `yaml:"allow_write"`
	Deny     patterns `yaml:"deny_write"`
	Examples patterns `yaml:"env_examples"`
}
type patterns []string

func (ps patterns) match(s string) bool {
	for _, p := range ps {
		if p == "**" {
			return true
		}
		if dir, recursive := strings.CutSuffix(p, "/**"); recursive {
			if !strings.Contains(dir, "*") {
				if strings.HasPrefix(s, dir+"/") {
					return true
				}
				continue
			}
			depth := strings.Count(dir, "/") + 2
			parts := strings.SplitN(s, "/", depth)
			if len(parts) != depth {
				continue
			}
			prefix := strings.Join(parts[:len(parts)-1], "/")
			if ok, _ := path.Match(dir, prefix); ok {
				return true
			}
			continue
		}
		if ok, _ := path.Match(p, s); ok {
			return true
		}
	}
	return false
}
func (ps patterns) validate() error {
	for _, p := range ps {
		if p == "**" {
			continue
		}
		if p == "." || !fs.ValidPath(p) || p != strings.TrimSpace(p) || strings.ContainsAny(p, "?[]\\⟨⟩") || strings.Contains(strings.TrimSuffix(p, "/**"), "**") {
			return fmt.Errorf("无效路径规则 %s", p)
		}
	}
	return nil
}
func (b rules) violation(name string) string {
	for _, part := range strings.Split(strings.ToLower(name), "/") {
		if part == ".git" {
			return "Git 内部文件"
		}
		if (part == ".env" || strings.HasPrefix(part, ".env.")) && !slices.Contains(b.Examples, name) {
			return "环境配置"
		}
	}
	if b.Deny.match(name) {
		return "deny_write"
	}
	if !b.Allow.match(name) {
		return "outside_allow_write"
	}
	return ""
}
func loadConfig() (config, error) {
	var c config
	data, err := read(".", "collar.yaml")
	if err != nil {
		return c, err
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err = d.Decode(&c); err != nil {
		return c, fmt.Errorf("collar.yaml: %w", err)
	}
	if d.Decode(new(any)) != io.EOF {
		return c, errors.New("collar.yaml 只能包含一个文档")
	}
	b := c.Boundary
	if strings.TrimSpace(c.Project) == "" || b.Allow == nil || b.Deny == nil || b.Examples == nil {
		return c, errors.New("请填写项目名和完整写入边界")
	}
	for _, ps := range []patterns{b.Allow, b.Deny, b.Examples, c.Anchors} {
		if err := ps.validate(); err != nil {
			return c, err
		}
	}
	for _, s := range b.Examples {
		if strings.Contains(s, "*") || path.Base(s) != ".env.example" || !b.Allow.match(s) {
			return c, fmt.Errorf("环境示例必须精确声明并允许写入 %s", s)
		}
	}
	for _, s := range slices.Concat(b.Allow, b.Examples) {
		if b.Deny.match(s) || !strings.Contains(s, "*") && b.violation(s) != "" {
			return c, fmt.Errorf("写入规则冲突 %s", s)
		}
	}
	if len(c.Validation) == 0 {
		return c, errors.New("至少配置一个验证阶段")
	}
	for stage, jobs := range c.Validation {
		if !slices.Contains(stages, stage) || len(jobs) == 0 {
			return c, fmt.Errorf("未知或空验证阶段 %s", stage)
		}
		seen := map[string]bool{}
		for i, j := range jobs {
			if strings.TrimSpace(j.Name) == "" || seen[j.Name] || strings.TrimSpace(j.Cmd) == "" || strings.Contains(j.Cmd, "⟨") {
				return c, fmt.Errorf("重复或无效命令 %s", j.Name)
			}
			seen[j.Name] = true
			if j.Kind == "" {
				jobs[i].Kind = "check"
			} else if kinds[j.Kind] == "" {
				return c, fmt.Errorf("未知验证类型 %s", j.Kind)
			}
			if j.Paths != nil && (stage == "release" || len(j.Paths) == 0) {
				return c, fmt.Errorf("%s 路径无效，release 始终全量", stage)
			}
			if err := j.Paths.validate(); err != nil {
				return c, err
			}
		}
	}
	return c, nil
}
