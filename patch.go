package collar

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

const ac = `AC-(?:P[0-9]{3}-)?[1-9][0-9]*`

var (
	patchName  = regexp.MustCompile(`^PATCH-([0-9]{3})-(.+)\.md$`)
	heading    = regexp.MustCompile(`^## (?:[0-9]+[.、] *)?验收标准`)
	itemRE     = regexp.MustCompile("^- (?:\\[[ xX]\\] )?(`?)(" + ac + ")(`?)\\s+(.+)$")
	badItem    = regexp.MustCompile(`^\s*[-*] .*?AC-`)
	pairRE     = regexp.MustCompile("^- (FROM|TO): *(`?)(" + ac + ")(`?)$")
	orphan     = regexp.MustCompile("^\\s*[-*] (?:\\[.\\] )?`?(AC-|FROM:|TO:)")
	refRE      = regexp.MustCompile(`\bAC-[A-Za-z0-9-]+`)
	parentLink = regexp.MustCompile(`\]\((?:\./)?spec\.md\)`)
)

type criterion struct {
	line int
	text string
}

func parseItem(line string) (string, string, bool) {
	m := itemRE.FindStringSubmatch(line)
	if m == nil || m[1] != m[3] {
		return "", "", false
	}
	return m[2], m[4], true
}
func criteria(lines []string) (map[string]criterion, error) {
	inside := false
	items := map[string]criterion{}
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			inside = heading.MatchString(line)
		}
		if !inside {
			continue
		}
		key, value, ok := parseItem(line)
		if ok {
			if _, found := items[key]; found {
				return nil, fmt.Errorf("重复验收项 %s", key)
			}
			items[key] = criterion{i, value}
		} else if badItem.MatchString(line) {
			return nil, fmt.Errorf("无法识别验收项，第 %d 行", i+1)
		}
	}
	if len(items) == 0 {
		return nil, errors.New("缺少可识别的验收标准")
	}
	return items, nil
}

type operation struct{ kind, key, value string }

func operations(text, num string) ([]operation, error) {
	if !strings.Contains(text, "覆盖范围") || !parentLink.MatchString(text) {
		return nil, errors.New("缺少覆盖范围或主规格链接")
	}
	var ops []operation
	var section, pending string
	seen := map[string]bool{}
	count := 0
	for i, raw := range strings.Split(text+"\n## End", "\n") {
		line := strings.TrimRight(raw, " \t\r")
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			if pending != "" || section != "" && count == 0 {
				return nil, fmt.Errorf("空章节或缺少 TO，第 %d 行", i+1)
			}
			section = ""
			count = 0
			if strings.HasPrefix(line, "### ") {
				section = line[4:]
				if seen[section] || !slices.Contains([]string{"ADDED", "MODIFIED", "REMOVED", "RENAMED"}, section) {
					return nil, fmt.Errorf("重复或未知变更章节 %s", section)
				}
				seen[section] = true
			}
			continue
		}
		if line == "" {
			continue
		}
		if section == "" {
			if orphan.MatchString(line) {
				return nil, fmt.Errorf("变更条目缺少对应章节，第 %d 行", i+1)
			}
			continue
		}
		key, value, ok := parseItem(line)
		if section == "RENAMED" {
			pair := pairRE.FindStringSubmatch(line)
			if pair == nil || pair[2] != pair[4] || (pending == "") != (pair[1] == "FROM") {
				return nil, fmt.Errorf("FROM/TO 不成对，第 %d 行", i+1)
			}
			key = pair[3]
		} else if !ok {
			return nil, fmt.Errorf("无法识别变更，第 %d 行", i+1)
		}
		if seen[key] {
			return nil, fmt.Errorf("重复引用 %s", key)
		}
		seen[key] = true
		if (section == "ADDED" || pending != "") && !strings.HasPrefix(key, "AC-P"+num+"-") {
			return nil, fmt.Errorf("新增编号必须属于 PATCH-%s", num)
		}
		if section == "RENAMED" {
			if pending == "" {
				pending = key
				continue
			}
			key, value, pending = pending, key, ""
		}
		ops = append(ops, operation{section, key, value})
		count++
	}
	if len(ops) == 0 {
		return nil, errors.New("无可执行的验收标准变更")
	}
	return ops, nil
}
func pointer(name string) string {
	file := path.Base(name)
	return "> 生效变更 [" + strings.TrimSuffix(file, ".md") + "](./" + file + ")"
}
func plan(spec, name string, ops []operation) (string, error) {
	lines := strings.Split(strings.TrimSuffix(spec, "\n"), "\n")
	ptr := pointer(name)
	if strings.Count("\n"+spec+"\n", "\n"+ptr+"\n") != 1 {
		return "", fmt.Errorf("主规格需要独立一行 %s", ptr)
	}
	items, err := criteria(lines)
	if err != nil {
		return "", err
	}
	expected := map[string]string{}
	last := 0
	for key, c := range items {
		expected[key] = c.text
		last = max(last, c.line)
	}
	var additions []string
	deleted := map[int]bool{}
	for _, op := range ops {
		key, value := op.key, op.value
		old, found := items[key]
		if op.kind == "ADDED" {
			if found {
				return "", fmt.Errorf("编号已存在 %s", key)
			}
			additions = append(additions, "- "+key+" "+value)
			expected[key] = value
			continue
		}
		if !found {
			return "", fmt.Errorf("不存在验收项 %s", key)
		}
		for _, next := range lines[old.line+1:] {
			if strings.TrimSpace(next) == "" {
				continue
			}
			if _, _, ok := parseItem(next); !ok && !strings.HasPrefix(next, "#") && !strings.HasPrefix(next, "> 生效变更 ") {
				return "", fmt.Errorf("%s 有附属说明，请先整理", key)
			}
			break
		}
		delete(expected, key)
		switch op.kind {
		case "REMOVED":
			deleted[old.line] = true
		case "RENAMED":
			if _, exists := items[value]; exists {
				return "", fmt.Errorf("编号已存在 %s", value)
			}
			lines[old.line] = strings.Replace(lines[old.line], key, value, 1)
			expected[value] = old.text
		case "MODIFIED":
			if value == old.text {
				return "", fmt.Errorf("%s 没有实际变化", key)
			}
			lines[old.line] = "- " + key + " " + value
			expected[key] = value
		}
	}
	var merged []string
	ptrCount := 0
	for i, line := range lines {
		if line == ptr {
			ptrCount++
			continue
		}
		if !deleted[i] {
			merged = append(merged, line)
		}
		if i == last {
			merged = append(merged, additions...)
		}
	}
	actual, err := criteria(merged)
	if err != nil {
		return "", err
	}
	got := map[string]string{}
	for k, v := range actual {
		got[k] = v.text
	}
	if ptrCount != 1 || !maps.Equal(got, expected) {
		return "", errors.New("部分变更未生效或指针重复")
	}
	return strings.Join(merged, "\n") + "\n", nil
}
