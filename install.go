package collar

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

//go:embed VERSION
var versionText string
var version = strings.TrimSpace(versionText)

//go:embed templates.txt starter/*.md starter/collar.yaml docs/README.md docs/architecture/ADR/0000-adr-template.md docs/runbook/*.md docs/specs/README.md docs/specs/_templates/*.md .agents/skills/collar-*/SKILL.md extensions/*.md extensions/*/*.md extensions/wiki/blue-print/*.md
var bundled embed.FS

const lockName = ".collar-lock.json"

var extensions = []string{"changelog", "wiki", "vendor", "proposal", "sunset", "commit-msg"}

type baseline struct {
	original   []byte
	Version    string            `json:"version"`
	Extensions []string          `json:"extensions"`
	Files      map[string]string `json:"files"`
}
type asset struct {
	group string
	data  []byte
}

func assets() map[string]asset {
	raw, _ := bundled.ReadFile("templates.txt")
	files := map[string]asset{}
	for line := range strings.Lines(string(raw)) {
		parts := strings.Fields(line)
		if len(parts) != 3 {
			panic("invalid embedded templates.txt")
		}
		group, src, dest := parts[0], parts[1], parts[2]
		if dest == "=" {
			dest = src
		}
		data, err := bundled.ReadFile(src)
		if err != nil || files[dest].data != nil {
			panic("invalid embedded template " + src)
		}
		files[dest] = asset{group, data}
	}
	return files
}

// Managed assets are text. A Git checkout with autocrlf must not cause upgrade conflicts.
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(normalized(b)))) }

var shaRE = regexp.MustCompile(`^[a-f0-9]{64}$`)

func readLock(root string) (baseline, error) {
	var b baseline
	data, err := optional(root, lockName)
	if err != nil || data == nil {
		return b, err
	}
	if err = json.Unmarshal(data, &b); err != nil || b.Files == nil || b.Version == "" {
		return b, errors.New("安装基线无效，请核对项目版本")
	}
	b.original = data
	for _, x := range b.Extensions {
		if !slices.Contains(extensions, x) {
			return b, fmt.Errorf("未知扩展 %s", x)
		}
	}
	all := assets()
	for name, sha := range b.Files {
		if !(strings.HasPrefix(name, "docs/") || strings.HasPrefix(name, ".agents/skills/collar-")) || all[name].group == "seed" || !shaRE.MatchString(sha) {
			return b, fmt.Errorf("非法基线 %s", name)
		}
		if _, err = local(root, name); err != nil {
			return b, err
		}
	}
	return b, nil
}
func enabled(a asset, b baseline) bool {
	return a.group == "core" || a.group == "seed" || slices.Contains(b.Extensions, a.group)
}

func sourceTree(root string) bool {
	return regular(filepath.Join(root, "templates.txt")) && regular(filepath.Join(root, "cmd/collar/main.go"))
}

func install(init bool, o options) error {
	root := o.target
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("请指定普通项目目录")
	}
	if sourceTree(root) {
		return errors.New("请选择独立项目目录")
	}
	b, err := readLock(root)
	if err != nil {
		return err
	}
	if b.Version == "" && !init {
		return errors.New("缺少安装基线，请先初始化")
	}
	if init && b.Version != "" && b.Version != version {
		return errors.New("请先使用 collar sync 预览升级")
	}
	if b.Files == nil {
		b.Files = map[string]string{}
		b.Extensions = []string{}
	}
	before := b.original
	if b.Version != "" && b.Version != version {
		fmt.Println("版本", b.Version, "→", version)
	}
	b.Version = version
	for _, x := range o.with {
		if !slices.Contains(extensions, x) {
			return fmt.Errorf("未知扩展 %s", x)
		}
		if !slices.Contains(b.Extensions, x) {
			b.Extensions = append(b.Extensions, x)
		}
	}
	slices.Sort(b.Extensions)
	choices := map[string]string{}
	for action, names := range map[string][]string{"keep": o.keep, "replace": o.replace, "remove": o.remove} {
		for _, n := range names {
			if choices[n] != "" {
				return fmt.Errorf("重复决定 %s", n)
			}
			choices[n] = action
		}
	}
	all := assets()
	names := fileSet{}
	for name, a := range all {
		if enabled(a, b) {
			names[name] = true
		}
	}
	for n := range b.Files {
		names[n] = true
	}
	var edits []edit
	conflict := false
	for _, name := range names.sorted() {
		a, available := all[name]
		prev, owned := b.Files[name]
		cur, err := optional(root, name)
		if err != nil {
			return err
		}
		if a.group == "seed" {
			if cur != nil {
				continue
			}
			if !init {
				fmt.Println("缺少项目自管文件", name)
				continue
			}
		}
		if owned && init {
			continue
		}
		if owned && choices[name] == "keep" {
			fmt.Println("保留本地", name)
			delete(choices, name)
			continue
		}
		unchanged := cur != nil && digest(cur) == prev
		if !available || !enabled(a, b) {
			switch {
			case cur != nil && !unchanged:
				conflict = true
				fmt.Println("冲突", name)
			case choices[name] == "remove":
				fmt.Println("删除", name)
				delete(choices, name)
				delete(b.Files, name)
				if cur != nil {
					edits = append(edits, edit{name, cur, nil})
				}
			default:
				fmt.Println("上游删除，保留", name)
			}
			continue
		}
		hash := digest(a.data)
		if cur != nil && digest(cur) == hash {
			if owned {
				b.Files[name] = hash
			} else {
				fmt.Println("同名自有文件", name)
			}
			continue
		}
		if (owned || cur != nil) && !unchanged {
			if !owned || choices[name] != "replace" {
				conflict = true
				fmt.Println("冲突", name)
				continue
			}
			delete(choices, name)
		}
		if cur == nil {
			fmt.Println("新增", name)
		} else {
			fmt.Println("修改", name)
		}
		edits = append(edits, edit{name, cur, a.data})
		if a.group != "seed" {
			b.Files[name] = hash
		}
	}
	if conflict {
		return errors.New("存在冲突，未写入任何文件")
	}
	if len(choices) > 0 {
		return fmt.Errorf("未匹配的确认项 %v", slices.Sorted(maps.Keys(choices)))
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	lock := edit{lockName, before, append(data, '\n')}
	if normalized(before) == string(lock.after) {
		lock.after = before
	}
	if !lock.unchanged() {
		edits = append(edits, lock)
	}
	if len(edits) == 0 {
		fmt.Println("无需更新")
		return nil
	}
	if !o.yes {
		fmt.Printf("预览 %d 个文件，确认后加 --yes\n", len(edits))
		return nil
	}
	if err = apply(root, edits); err != nil {
		return err
	}
	fmt.Printf("已更新 %d 个文件，暂存区未修改\n", len(edits))
	return nil
}
