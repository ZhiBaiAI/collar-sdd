package collar

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func local(root, name string) (string, error) {
	if !fs.ValidPath(name) || name == "." || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:\x00") {
		return "", fmt.Errorf("非法路径 %q", name)
	}
	p := root
	for _, part := range strings.Split(name, "/") {
		if strings.EqualFold(part, ".git") {
			return "", fmt.Errorf("禁止访问 Git 内部路径 %s", name)
		}
		p = filepath.Join(p, part)
		info, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("路径包含软链 %s", p)
		}
	}
	return p, nil
}
func read(root, name string) ([]byte, error) {
	p, err := local(root, name)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("需要普通文件 %s", name)
	}
	return os.ReadFile(p)
}
func optional(root, name string) ([]byte, error) {
	data, err := read(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

type edit struct {
	name          string
	before, after []byte // nil means absent
}

func (e edit) unchanged() bool {
	return (e.before == nil) == (e.after == nil) && bytes.Equal(e.before, e.after)
}

type stagedEdit struct {
	edit
	dest, tmp, backup string
	written           bool
}

func apply(root string, edits []edit) error { return transact(root, edits, 0644, os.Rename) }

// Prepare every file beside its destination before replacing the first.
// Keep the original backup if the filesystem refuses a rollback.
func transact(root string, edits []edit, modeNew fs.FileMode, rename func(string, string) error) (result error) {
	var staged []*stagedEdit
	defer func() {
		for _, f := range slices.Backward(staged) {
			if f.tmp != "" {
				result = errors.Join(result, os.Remove(f.tmp))
			}
			if f.backup != "" {
				if result == nil {
					continue
				}
				result = errors.Join(result, os.Rename(f.backup, f.dest))
			} else if result != nil && f.written {
				result = errors.Join(result, os.Remove(f.dest))
			}
		}
		if result == nil {
			for _, f := range staged {
				if f.backup != "" {
					result = errors.Join(result, os.Remove(f.backup))
				}
			}
		}
	}()
	for _, e := range edits {
		if e.unchanged() {
			continue
		}
		dest, err := local(root, e.name)
		if err != nil {
			return err
		}
		dir := filepath.Dir(dest)
		if err = os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, ".collar-*")
		if err != nil {
			return err
		}
		f := &stagedEdit{edit: e, dest: dest, tmp: tmp.Name()}
		staged = append(staged, f)
		mode := modeNew
		if st, err := os.Stat(dest); err == nil {
			mode = st.Mode().Perm()
		}
		_, err = tmp.Write(e.after)
		if err = errors.Join(err, tmp.Chmod(mode), tmp.Close()); err != nil {
			return err
		}
	}
	for _, f := range staged {
		data, err := optional(root, f.name)
		if err != nil {
			return err
		}
		if (data == nil) != (f.before == nil) || !bytes.Equal(data, f.before) {
			return fmt.Errorf("文件在预览后发生变化 %s", f.name)
		}
		if data != nil {
			backup := f.tmp + ".old"
			if err := rename(f.dest, backup); err != nil {
				return err
			}
			f.backup = backup
		}
		if f.after != nil {
			if err := rename(f.tmp, f.dest); err != nil {
				return err
			}
			f.tmp = ""
			f.written = true
		}
	}
	return nil
}
