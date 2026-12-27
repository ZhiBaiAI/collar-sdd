package collar

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

const help = `Collar SDD · 项目规格与验证

  collar init [--target 目录] [--with 扩展] [--yes]     预览或初始化
  collar sync [--with 扩展] [--yes]                   预览或升级
              [--keep 路径 | --replace 路径 | --remove 路径]
  collar doctor | check | status | anchors [--json]
  collar boundary [--staged | --worktree | --all | --range A..B]
  collar verify fast|commit|release [范围] [--json]
  collar new feature 业务域目录 名称 [--with-tests]
  collar new patch|proposal|sunset 功能目录 名称
  collar converge PATCH路径 [--apply]
  collar hooks [--check | --remove]
  collar changelog [A..B | --since 日期 | --limit 数量]
  collar version

在项目根目录执行。使用 collar <命令> --help 查看选项。`

type report struct {
	Scope  string   `json:"scope,omitempty"`
	OK     bool     `json:"ok"`
	Errors []string `json:"errors"`
	Notes  []string `json:"notes"`
	*verification
	*bounds
	*inventory
	*anchorList
}

func (r *report) fail(err error) {
	if err != nil {
		r.Errors = append(r.Errors, err.Error())
	}
}
func (r *report) print() {
	if r.inventory != nil {
		for _, s := range r.Specs {
			fmt.Println(s.Path, s.Status, s.Owner)
		}
		for _, s := range r.Pending {
			fmt.Println(s)
		}
	}
	if r.bounds != nil {
		fmt.Printf("%s 检查 %d 个文件\n", r.Scope, r.Checked)
		for _, v := range r.Violations {
			fmt.Println(v.File, v.Rule)
		}
	}
	if r.anchorList != nil {
		if !r.Enabled {
			fmt.Println("外置逻辑检查未启用")
		}
		for _, a := range r.Anchors {
			fmt.Println(a.Path, a.Name, a.Owner, a.Risk)
		}
	}
	for _, n := range r.Notes {
		fmt.Println(n)
	}
	for _, e := range r.Errors {
		fmt.Fprintln(os.Stderr, e)
	}
	result := "失败"
	if r.OK {
		result = "通过"
	}
	if r.verification != nil {
		r.verification.print(result)
	} else {
		fmt.Println(result)
	}
}

type options struct {
	json, yes, apply, tests, check, removeHooks bool
	target, scope, since                        string
	limit                                       int
	with, keep, replace, remove                 []string
}

func parse(action string, args []string) (options, []string, error) {
	var o options
	fs := flag.NewFlagSet("collar "+action, flag.ContinueOnError)
	list := func(name, desc string, target *[]string) {
		fs.Func(name, desc, func(s string) error {
			if s == "" || slices.Contains(*target, s) {
				return fmt.Errorf("空值或重复项 %q", s)
			}
			*target = append(*target, s)
			return nil
		})
	}
	pos := func(n int) []string {
		n = min(n, len(args))
		for i, a := range args[:n] {
			if strings.HasPrefix(a, "-") {
				n = i
				break
			}
		}
		p := args[:n]
		args = args[n:]
		return p
	}
	var leading []string
	var staged, worktree, all bool
	var interval string
	var ranges int
	switch action {
	case "init", "sync":
		if action == "init" {
			fs.StringVar(&o.target, "target", ".", "已有目录")
		} else {
			o.target = "."
			list("keep", "保留本地定制", &o.keep)
			list("remove", "删除已下线文件", &o.remove)
			list("replace", "替换已登记文件", &o.replace)
		}
		fs.BoolVar(&o.yes, "yes", false, "应用变更")
		list("with", strings.Join(extensions, ", "), &o.with)
	case "new":
		leading = pos(3)
		fs.BoolVar(&o.tests, "with-tests", false, "生成验收记录")
	case "converge":
		leading = pos(1)
		fs.BoolVar(&o.apply, "apply", false, "合并已验证变更")
	case "hooks":
		fs.BoolVar(&o.check, "check", false, "检查装配")
		fs.BoolVar(&o.removeHooks, "remove", false, "仅移除本工具安装的钩子")
	case "changelog":
		leading = pos(1)
		fs.StringVar(&o.since, "since", "", "起始日期 YYYY-MM-DD")
		fs.IntVar(&o.limit, "limit", 0, "提交数量")
	case "verify", "boundary":
		if action == "verify" {
			leading = pos(1)
		}
		fs.BoolVar(&staged, "staged", false, "暂存范围")
		fs.BoolVar(&worktree, "worktree", false, "工作区")
		fs.BoolVar(&all, "all", false, "全部受 Git 管理的文件")
		fs.Func("range", "A..B 或 A...B", func(s string) error {
			ranges++
			interval = s
			return nil
		})
		fallthrough
	case "doctor", "status", "check", "anchors":
		fs.BoolVar(&o.json, "json", false, "输出 JSON")
	default:
		return o, nil, fmt.Errorf("未知命令 %q", action)
	}
	if err := fs.Parse(args); err != nil {
		return o, nil, err
	}
	p := append(leading, fs.Args()...)
	count := map[string]int{"verify": 1, "new": 3, "converge": 1}[action]
	if action == "changelog" && len(p) == 1 {
		count = 1
	}
	if len(p) != count || o.check && o.removeHooks {
		return o, nil, errors.New("参数错误，执行 collar help 查看用法")
	}
	if action == "verify" && !slices.Contains(stages, p[0]) {
		return o, nil, errors.New("请选择 fast、commit 或 release")
	}
	if action == "verify" || action == "boundary" {
		if ranges > 1 || ranges == 1 && !intervalRE.MatchString(interval) {
			return o, nil, errors.New("Git 区间无效")
		}
		for name, enabled := range map[string]bool{"all": all, "worktree": worktree, "staged": staged, interval: interval != ""} {
			if enabled {
				if o.scope != "" {
					return o, nil, errors.New("只能选择一个范围")
				}
				o.scope = name
			}
		}
		if o.scope == "" {
			o.scope = "staged"
			if action == "verify" && p[0] != "commit" {
				o.scope = "worktree"
			}
		}
	}
	return o, p, nil
}

// Run executes one CLI invocation from the project root.
func Run(args []string) int {
	if len(args) == 0 || slices.Contains([]string{"-h", "--help", "help"}, args[0]) {
		fmt.Println(help)
		return 0
	}
	action := args[0]
	if action == "version" || action == "--version" {
		fmt.Println(version)
		return 0
	}
	hook := action == "hook"
	if hook {
		if len(args) < 2 {
			return 2
		}
		switch args[1] {
		case "pre-commit":
			args = []string{"verify", "commit"}
		case "pre-push":
			args = []string{"check"}
		case "commit-msg":
			if len(args) != 3 {
				return 2
			}
			if err := checkTitle(args[2]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			return 0
		default:
			return 2
		}
		action = args[0]
	}
	o, p, err := parse(action, args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	code := 1
	r := report{Errors: []string{}, Notes: []string{}}
	if err != nil {
		code = 2
	} else {
		switch action {
		case "init", "sync":
			err = install(action == "init", o)
		case "status":
			r.inventory = inspect(nil, &r)
		case "hooks":
			err = hooks(o)
		case "changelog":
			err = changelog(p, o)
		default:
			err = project(action, o, p, hook, &r)
		}
	}
	r.fail(err)
	r.OK = len(r.Errors) == 0
	if o.json {
		if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	} else if !r.OK || slices.Contains([]string{"status", "verify", "boundary", "doctor", "anchors", "check"}, action) {
		r.print()
	}
	if !r.OK {
		return code
	}
	return 0
}

func project(action string, o options, p []string, hook bool, r *report) error {
	r.Scope = o.scope
	lock, err := readLock(".")
	if err != nil {
		return err
	}
	if lock.Version == "" && !sourceTree(".") {
		return errors.New("缺少安装基线，请先初始化")
	}
	if lock.Version != "" && lock.Version != version {
		return fmt.Errorf("项目需要 Collar %s，当前 %s。请切换版本或预览 collar sync", lock.Version, version)
	}
	switch action {
	case "new":
		return create(p[0], p[1], p[2], o.tests)
	case "converge":
		return converge(p[0], o.apply)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	switch action {
	case "boundary":
		c, err := changes(o.scope)
		if err != nil {
			return err
		}
		r.bounds = boundary(cfg.Boundary, c)
		if len(r.Violations) > 0 {
			return errors.New("存在越界变更")
		}
	case "verify":
		start := time.Now()
		c, err := changes(o.scope)
		if err != nil {
			return err
		}
		for _, v := range boundary(cfg.Boundary, c).Violations {
			r.fail(fmt.Errorf("%s %s", v.File, v.Rule))
		}
		scope := c.files
		if p[0] == "release" {
			scope = nil
		}
		structure(cfg, lock, scope, r)
		r.verification = verify(cfg, p[0], o.scope, c, hook, o.json, r, start)
	case "anchors":
		r.anchorList = anchors(cfg.Anchors, nil, r)
	case "check", "doctor":
		structure(cfg, lock, nil, r)
		if action == "doctor" {
			doctor(cfg, r)
		}
	}
	return nil
}
