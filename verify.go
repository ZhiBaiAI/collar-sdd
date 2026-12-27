package collar

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"
)

type counts struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}
type outcome struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Cmd     string   `json:"cmd"`
	Seconds float64  `json:"seconds"`
	Matched []string `json:"matched,omitempty"`
	Status  string   `json:"status"`
	Exit    *int     `json:"exit,omitempty"`
	Stdout  string   `json:"stdout,omitempty"`
	Stderr  string   `json:"stderr,omitempty"`
}
type verification struct {
	Stage       string             `json:"stage"`
	Revision    string             `json:"revision"`
	Dirty       bool               `json:"dirty"`
	Files       []string           `json:"files"`
	PreflightOK bool               `json:"preflight_ok"`
	Executed    int                `json:"executed"`
	Summary     map[string]*counts `json:"summary"`
	Jobs        []*outcome         `json:"jobs"`
	Seconds     float64            `json:"seconds"`
}

func (v *verification) print(result string) {
	state := "干净"
	if v.Dirty {
		state = "有未提交改动"
	}
	fmt.Printf("%s · HEAD %s · 工作区%s · 范围内 %d 个文件\n", v.Stage, v.Revision, state, len(v.Files))
	for _, j := range v.Jobs {
		fmt.Printf("%s %s %s (%.3fs)\n", j.Status, j.Name, j.Cmd, j.Seconds)
	}
	for _, k := range []string{"check", "test", "acceptance"} {
		c := v.Summary[k]
		if c.Passed+c.Failed+c.Skipped == 0 {
			fmt.Println(kinds[k], "未配置")
			continue
		}
		fmt.Printf("%s 通过 %d 项，失败 %d 项，跳过 %d 项\n", kinds[k], c.Passed, c.Failed, c.Skipped)
	}
	fmt.Printf("阶段%s · 项目命令执行 %d 项，跳过 %d 项 · %.3fs\n", result, v.Executed, len(v.Jobs)-v.Executed, v.Seconds)
}
func verify(cfg config, stage, scope string, c changeSet, hook, quiet bool, r *report, start time.Time) *verification {
	jobs := cfg.Validation[stage]
	if len(jobs) == 0 {
		if hook {
			r.Notes = append(r.Notes, "未配置 commit 命令，仅执行暂存范围的前置检查")
		} else {
			r.fail(fmt.Errorf("尚未配置 %s 验证", stage))
		}
	}
	v := &verification{Stage: stage, Revision: c.revision, Dirty: c.dirty, Files: c.files.sorted(), PreflightOK: len(r.Errors) == 0, Jobs: []*outcome{}, Summary: map[string]*counts{}}
	for k := range kinds {
		v.Summary[k] = &counts{}
	}
	for _, j := range jobs {
		row := &outcome{Name: j.Name, Kind: j.Kind, Cmd: j.Cmd}
		v.Jobs = append(v.Jobs, row)
		count := v.Summary[j.Kind]
		if len(r.Errors) > 0 {
			row.Status = "跳过，前置检查失败"
			if v.PreflightOK {
				row.Status = "跳过，前序命令失败"
			}
			count.Skipped++
			continue
		}
		if j.Paths != nil {
			for _, file := range v.Files {
				if j.Paths.match(file) {
					row.Matched = append(row.Matched, file)
				}
			}
			if len(row.Matched) == 0 {
				row.Status = "跳过，无关联变更"
				count.Skipped++
				continue
			}
		}
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd.exe", "/d", "/s", "/c", j.Cmd)
		} else {
			cmd = exec.Command("sh", "-c", j.Cmd)
		}
		cmd.Env = append(os.Environ(), "COLLAR_SCOPE="+scope)
		var out, stderr bytes.Buffer
		if quiet {
			cmd.Stdout = &out
			cmd.Stderr = &stderr
		} else {
			fmt.Println("执行", j.Name, "·", j.Cmd)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
		}
		t := time.Now()
		err := cmd.Run()
		row.Seconds = time.Since(t).Seconds()
		row.Stdout = out.String()
		row.Stderr = stderr.String()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			row.Status = "未执行，启动失败"
			count.Skipped++
			r.fail(err)
			continue
		}
		v.Executed++
		code := cmd.ProcessState.ExitCode()
		row.Exit = &code
		if err != nil {
			row.Status = "失败"
			count.Failed++
			r.fail(fmt.Errorf("%s 退出码 %d", j.Name, code))
		} else {
			row.Status = "通过"
			count.Passed++
		}
	}
	v.Seconds = time.Since(start).Seconds()
	return v
}
