package collar

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var prefixRE = regexp.MustCompile("^[a-z]+")
var breakingRE = regexp.MustCompile(`^[a-z]+(\([^)]*\))?!:`)

func changelog(args []string, o options) error {
	opts := []string{"log", "--date=short", "--format=%ad%x00%h%x00%an%x00%s"}
	if o.limit < 0 {
		return fmt.Errorf("无效数量")
	}
	if o.since != "" {
		if _, err := time.Parse(time.DateOnly, o.since); err != nil {
			return err
		}
		opts = append(opts, "--since="+o.since)
	}
	if len(args) > 0 {
		v, err := interval(args[0])
		if err != nil {
			return err
		}
		opts = append(opts, v)
	} else if o.since == "" && o.limit == 0 {
		o.limit = 30
	}
	if o.limit > 0 {
		opts = append(opts, fmt.Sprintf("-n%d", o.limit))
	}
	raw, err := git(append(opts, "--")...)
	if err != nil {
		return err
	}
	names := []string{"破坏性变更", "新增与演进", "修复", "重构与性能", "下线与归档", "文档与杂项"}
	groups := make([][]string, len(names))
	for line := range strings.SplitSeq(strings.TrimSpace(raw), "\n") {
		parts := strings.SplitN(line, "\x00", 4)
		if len(parts) != 4 {
			continue
		}
		s := parts[3]
		idx := 5
		if breakingRE.MatchString(s) || strings.Contains(s, "BREAKING") {
			idx = 0
		} else if title.MatchString(s) {
			switch prefixRE.FindString(s) {
			case "feat", "feature":
				idx = 1
			case "fix", "patch":
				idx = 2
			case "refactor", "perf":
				idx = 3
			case "sunset":
				idx = 4
			}
		}
		groups[idx] = append(groups[idx], fmt.Sprintf("- %s (%s, %s, @%s)", s, parts[1], parts[0], parts[2]))
	}
	fmt.Println("# 变更摘要", time.Now().Format(time.DateOnly))
	for i, lines := range groups {
		if len(lines) > 0 {
			fmt.Printf("\n## %s\n\n%s\n", names[i], strings.Join(lines, "\n"))
		}
	}
	return nil
}
