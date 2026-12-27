package collar

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

var hookNames = []string{"pre-commit", "pre-push", "commit-msg"}

func hookContent(name string) string {
	return "#!/bin/sh\nexec collar hook " + name + " \"$@\"\n"
}
func hookDir() (string, bool, error) {
	name, err := git("rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", false, err
	}
	base, err := git("rev-parse", "--git-common-dir")
	if err != nil {
		return "", false, err
	}
	dir := filepath.Clean(strings.TrimSpace(name))
	normal := filepath.Join(strings.TrimSpace(base), "hooks")
	return dir, dir != normal, nil
}
func checkHooks(r *report) {
	dir, custom, err := hookDir()
	if err != nil {
		r.fail(err)
		return
	}
	if custom {
		r.Notes = append(r.Notes, "自定义钩子，未验证集成状态 "+dir)
		return
	}
	installed := false
	for _, n := range hookNames {
		data, err := optional(dir, n)
		if err != nil {
			r.fail(err)
			return
		}
		if string(data) == hookContent(n) {
			installed = true
		}
	}
	if !installed {
		r.Notes = append(r.Notes, "未启用 Collar 内置钩子")
		return
	}
	r.fail(hooks(options{check: true}))
}
func hooks(o options) error {
	dir, custom, err := hookDir()
	if err != nil {
		return err
	}
	if custom {
		return fmt.Errorf("已有自定义钩子目录 %s，请手动集成", dir)
	}
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return errors.New("钩子目录必须为普通目录")
	}
	lock, err := readLock(".")
	if err != nil {
		return err
	}
	if !o.removeHooks && lock.Version != version {
		return errors.New("请核对安装基线和命令版本")
	}
	var edits []edit
	for _, name := range hookNames {
		data, err := optional(dir, name)
		if err != nil {
			return err
		}
		content := hookContent(name)
		if o.removeHooks {
			if string(data) == content {
				edits = append(edits, edit{name, data, nil})
			}
			continue
		}
		if name == "commit-msg" && !slices.Contains(lock.Extensions, name) {
			continue
		}
		if data == nil {
			if o.check {
				return fmt.Errorf("缺少钩子 %s", name)
			}
			edits = append(edits, edit{name, nil, []byte(content)})
			continue
		}
		if string(data) != content {
			return fmt.Errorf("请保留已有钩子 %s，手动集成", name)
		}
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if runtime.GOOS != "windows" && st.Mode()&0111 == 0 {
			return fmt.Errorf("钩子不可执行 %s", name)
		}
	}
	if !o.removeHooks {
		if _, err := exec.LookPath("collar"); err != nil {
			return errors.New("请先将 collar 放入 Git 可访问的 PATH")
		}
	}
	if err := transact(dir, edits, 0755, os.Rename); err != nil {
		return err
	}
	if !o.check {
		fmt.Println("Git 钩子已更新", dir)
	}
	return nil
}

var title = regexp.MustCompile(`^(feat|feature|fix|patch|sunset|docs|chore|refactor|test|ci|build|perf|style|revert)(\([^)]*\))?!?: .{2,}`)

func checkTitle(name string) error {
	data, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	first, _, _ := strings.Cut(string(data), "\n")
	if !strings.HasPrefix(first, "WIP") && !strings.HasPrefix(first, "wip") && !title.MatchString(first) {
		return errors.New("请使用类似 fix(chat): 避免重复发送 的提交标题")
	}
	return nil
}
