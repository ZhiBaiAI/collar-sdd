package collar

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const specRoot = "docs/specs"

type feature struct {
	Domain  string `json:"domain"`
	Feature string `json:"feature"`
	Path    string `json:"path"`
	Status  string `json:"status"`
	Owner   string `json:"owner"`
}
type inventory struct {
	Specs   []feature `json:"specs"`
	Pending []string  `json:"pending"`
}

var (
	metadataRE = regexp.MustCompile(`(?m)^\| *(状态|负责人|生效日期) *\| *([^|\n]+)\|`)
	activeRE   = regexp.MustCompile(`(?m)^> 生效变更 .*?\(\./(.+?)\)$`)
	nameRE     = regexp.MustCompile(`^[\pL\pN][\pL\pN_-]*$`)
	closedRE   = regexp.MustCompile(`(?m)^\| *状态 *\| *已验证 *\|`)
	numberedRE = regexp.MustCompile(`^[A-Z]+-([0-9]+)-`)
)

func fields(text string) (map[string]string, error) {
	values := map[string]string{}
	for _, m := range metadataRE.FindAllStringSubmatch(text, -1) {
		if _, ok := values[m[1]]; ok {
			return nil, fmt.Errorf("重复字段 %s", m[1])
		}
		values[m[1]] = strings.TrimSpace(m[2])
	}
	return values, nil
}
func activeDir(dir string) bool {
	if !strings.HasPrefix(dir, specRoot+"/") || !fs.ValidPath(dir) {
		return false
	}
	for _, part := range strings.Split(dir, "/") {
		if strings.HasPrefix(part, "_") || strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}
func inspect(scope fileSet, r *report) *inventory {
	inv := &inventory{[]feature{}, []string{}}
	dirs := fileSet{}
	if scope == nil {
		err := filepath.WalkDir(specRoot, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			file = filepath.ToSlash(file)
			if d.IsDir() {
				if file != specRoot && !activeDir(file) {
					return filepath.SkipDir
				}
			} else if strings.HasSuffix(file, ".md") && activeDir(path.Dir(file)) {
				dirs[path.Dir(file)] = true
			}
			return nil
		})
		if !errors.Is(err, fs.ErrNotExist) {
			r.fail(err)
		}
	} else {
		for file := range scope {
			if dir := path.Dir(file); activeDir(dir) {
				dirs[dir] = true
			}
		}
	}
	for _, dir := range dirs.sorted() {
		if _, err := review(dir, "", inv, r); err != nil {
			r.fail(fmt.Errorf("%s: %w", dir, err))
		}
	}
	return inv
}
func normalized(data []byte) string { return strings.ReplaceAll(string(data), "\r\n", "\n") }
func review(dir, selected string, inv *inventory, r *report) (string, error) {
	file := dir + "/spec.md"
	data, err := optional(".", file)
	if err != nil {
		return "", err
	}
	spec := normalized(data)
	meta, err := fields(spec)
	if err != nil {
		return "", err
	}
	draft := meta["状态"] == "草稿"
	if data != nil {
		inv.Specs = append(inv.Specs, feature{strings.TrimPrefix(path.Dir(dir), specRoot+"/"), path.Base(dir), file, meta["状态"], meta["负责人"]})
		if !draft && strings.Contains(spec, "⟨") {
			return "", errors.New("正式规格有未填内容")
		}
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	effective := spec
	var chosen string
	active, used, numbers := fileSet{}, fileSet{}, fileSet{}
	for _, entry := range entries {
		n := entry.Name()
		isPatch := strings.HasPrefix(n, "PATCH-")
		if !strings.HasSuffix(n, ".md") || !(isPatch || strings.HasPrefix(n, "SUNSET-") || strings.HasPrefix(n, "PROPOSAL-")) {
			continue
		}
		name := dir + "/" + n
		raw, err := read(".", name)
		if err != nil {
			return "", err
		}
		text := normalized(raw)
		m, err := fields(text)
		if err != nil {
			return "", err
		}
		state := m["状态"]
		if !slices.Contains([]string{"已收敛", "已废弃", "已归档", "已通过", "已驳回"}, state) {
			inv.Pending = append(inv.Pending, name+" "+state)
		}
		if !isPatch {
			continue
		}
		if data == nil {
			return "", fmt.Errorf("%s 缺少主规格", n)
		}
		match := patchName.FindStringSubmatch(n)
		if match == nil || numbers[match[1]] {
			return "", fmt.Errorf("编号无效或重复 %s", n)
		}
		num := match[1]
		numbers[num] = true
		if state == "已收敛" || state == "已废弃" || state == "草稿" {
			continue
		}
		if draft || state != "实施中" && state != "已验证" || strings.Contains(text, "⟨") {
			return "", fmt.Errorf("%s 主规格未确认或变更无效", n)
		}
		ops, err := operations(text, num)
		if err != nil {
			return "", fmt.Errorf("%s: %w", n, err)
		}
		for _, op := range ops {
			if used[op.key] || op.kind == "RENAMED" && used[op.value] {
				return "", fmt.Errorf("并行变更涉及相同验收项 %s", op.key)
			}
			used[op.key] = true
			if op.kind == "RENAMED" {
				used[op.value] = true
			}
		}
		single, err := plan(spec, n, ops)
		if err != nil {
			return "", fmt.Errorf("%s: %w", n, err)
		}
		if name == selected {
			chosen = single
		}
		if effective == spec {
			effective = single
		} else {
			effective, err = plan(effective, n, ops)
			if err != nil {
				return "", err
			}
		}
		active[n] = true
		if d := m["生效日期"]; d != "" {
			date, err := time.ParseInLocation(time.DateOnly, d, time.Local)
			if err != nil {
				return "", err
			}
			if time.Now().After(date.AddDate(0, 0, 14)) {
				r.Notes = append(r.Notes, name+" 已生效至少 14 天，请评估整合")
			}
		}
	}
	for _, m := range activeRE.FindAllStringSubmatch(spec, -1) {
		if !active[m[1]] {
			return "", fmt.Errorf("失效的变更链接 %s", m[1])
		}
	}
	if len(active) >= 3 {
		r.Notes = append(r.Notes, dir+" 有多份生效变更，请评估整合")
	}
	if !draft && data != nil {
		items, err := criteria(strings.Split(effective, "\n"))
		if err != nil {
			return "", err
		}
		tests, err := optional(".", dir+"/tests.md")
		if err != nil {
			return "", err
		}
		if tests != nil {
			refs := fileSet{}
			for _, k := range refRE.FindAllString(string(tests), -1) {
				refs[k] = true
			}
			for k := range items {
				if !refs[k] {
					return "", fmt.Errorf("tests.md 缺少 %s", k)
				}
			}
			if len(refs) != len(items) {
				return "", errors.New("tests.md 编号不一致")
			}
		}
	}
	if selected != "" && chosen == "" {
		return "", errors.New("目标变更未生效")
	}
	return chosen, nil
}
func converge(name string, yes bool) error {
	name = filepath.ToSlash(name)
	dir := path.Dir(name)
	if !activeDir(dir) || !patchName.MatchString(path.Base(name)) {
		return errors.New("请指定生效目录中的 PATCH 文件")
	}
	patch, err := read(".", name)
	if err != nil {
		return err
	}
	meta, err := fields(string(patch))
	if err != nil {
		return err
	}
	if meta["状态"] == "已收敛" {
		fmt.Println("已收敛，未重复执行")
		return nil
	}
	if meta["状态"] != "已验证" {
		return errors.New("仅允许合并已验证的变更")
	}
	spec := dir + "/spec.md"
	before, err := read(".", spec)
	if err != nil {
		return err
	}
	merged, err := review(dir, name, &inventory{}, &report{})
	if err != nil {
		return err
	}
	if bytes.Contains(before, []byte("\r\n")) {
		merged = strings.ReplaceAll(merged, "\n", "\r\n")
	}
	closed := closedRE.ReplaceAll(patch, []byte("| 状态 | 已收敛 |"))
	if bytes.Equal(closed, patch) {
		return errors.New("无法更新变更状态")
	}
	fmt.Printf("%s → 已收敛\n%s 合并后全文\n%s", name, spec, merged)
	if !yes {
		fmt.Println("预览，核对后加 --apply 合并")
		return nil
	}
	return apply(".", []edit{{spec, before, []byte(merged)}, {name, patch, closed}})
}
func create(kind, dir, name string, tests bool) error {
	dir = filepath.ToSlash(dir)
	if !activeDir(dir) || !nameRE.MatchString(name) || !slices.Contains([]string{"feature", "patch", "proposal", "sunset"}, kind) {
		return errors.New("无效的规格类型、目录或名称")
	}
	if _, err := local(".", dir); err != nil {
		return err
	}
	files := map[string]string{}
	number := ""
	if kind == "feature" {
		folder := dir + "/" + name
		if _, err := os.Lstat(folder); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("目录已存在或不可访问 %s", folder)
		}
		files[folder+"/spec.md"] = kind
		if tests {
			files[folder+"/tests.md"] = "tests"
		}
	} else {
		if tests || !regular(dir+"/spec.md") {
			return errors.New("需要已有功能目录，--with-tests 仅用于 feature")
		}
		prefix := strings.ToUpper(kind) + "-"
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		maxID := 0
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), prefix) {
				continue
			}
			if m := numberedRE.FindStringSubmatch(e.Name()); m != nil {
				id, err := strconv.Atoi(m[1])
				if err != nil {
					return err
				}
				maxID = max(id, maxID)
			}
		}
		if maxID >= 999 {
			return errors.New("编号已用完")
		}
		number = fmt.Sprintf("%03d", maxID+1)
		files[dir+"/"+prefix+number+"-"+name+".md"] = kind
	}
	var edits []edit
	for file, k := range files {
		tpl := specRoot + "/_templates/" + k + ".md"
		if (k == "proposal" || k == "sunset") && sourceTree(".") {
			tpl = "extensions/" + k + ".md"
		}
		raw, err := read(".", tpl)
		if err != nil {
			return fmt.Errorf("请检查 %s 模板或启用对应扩展: %w", k, err)
		}
		content := strings.NewReplacer("{name}", name, "{NNN}", number).Replace(string(raw))
		edits = append(edits, edit{file, nil, []byte(content)})
	}
	if err := apply(".", edits); err != nil {
		return err
	}
	for _, e := range edits {
		fmt.Println(e.name)
		if kind == "patch" {
			fmt.Println(pointer(e.name))
		}
	}
	return nil
}
