package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"lazynoodle/tui"
)

func doctorLocal(root string, en bool) ([]string, bool) {
	tr := func(zh, english string) string {
		if en {
			return english
		}
		return zh
	}
	pass, warn, fail := tr("通过", "OK"), tr("警告", "WARN"), tr("错误", "ERROR")
	var lines []string
	ok := true
	report := func(level, name, detail string) {
		lines = append(lines, fmt.Sprintf("[%s] %s %s", level, name, detail))
		if level == fail {
			ok = false
		}
	}

	for _, name := range []string{"git", "lsof", "noodle", "codex", "claude", "agy"} {
		if path, err := exec.LookPath(name); err == nil {
			report(pass, name, fmt.Sprintf("%q", path))
		} else if name == "git" || name == "lsof" || name == "noodle" {
			report(fail, name, tr("在 PATH 中未找到可执行文件", "executable not found on PATH"))
		} else {
			report(warn, name, tr("未找到可选执行者", "optional provider not found"))
		}
	}

	info, err := os.Stat(filepath.Join(root, ".git"))
	switch {
	case err == nil && info.IsDir():
		report(pass, ".git", tr("目录存在", "directory present"))
	case err == nil && info.Mode().IsRegular():
		report(pass, ".git", tr("工作树文件存在", "worktree file present"))
	default:
		report(fail, ".git", tr("项目根目录缺少有效的 Git 标记", "missing or invalid Git marker at project root"))
	}

	// Never print decoder errors, which may include raw configuration values.
	var cfg struct {
		connectionConfig
		Mode     string
		Adapters struct {
			Backlog struct {
				Scripts map[string]string
			}
		}
	}
	const config = ".noodle.toml"
	path := filepath.Join(root, config)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		report(fail, config, tr("请确认项目根目录。新项目参考 https://github.com/poteto/noodle#install ，也可运行 lazynoodle demo", "Check the project root. For setup see https://github.com/poteto/noodle#install or try lazynoodle demo"))
		return lines, false
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		report(fail, config, tr("检查读取权限、TOML 语法和字段类型", "Check read access, TOML syntax and field types"))
		return lines, false
	}
	if err := cfg.validate(en); err != nil {
		report(fail, config, err.Error())
		return lines, false
	}
	report(pass, config, tr("解析成功", "parsed successfully"))
	if cfg.Mode == "supervised" {
		report(pass, "mode", "supervised")
	} else {
		report(warn, "mode", tr("未设置为监督模式 supervised", "not set to supervised"))
	}

	const section = "adapters.backlog.scripts"
	scripts := cfg.Adapters.Backlog.Scripts
	if len(scripts) == 0 {
		report(warn, section, tr("未声明脚本路径", "no script paths declared"))
	}
	resolve := func(path string) string {
		if filepath.IsAbs(path) {
			return path
		}
		return filepath.Join(root, path)
	}
	for _, action := range slices.Sorted(maps.Keys(scripts)) {
		name := section + "." + strings.Map(func(r rune) rune {
			if !strconv.IsPrint(r) {
				return '?'
			}
			return r
		}, action)
		command := strings.TrimSpace(scripts[action])
		if command == "" {
			report(fail, name, tr("脚本路径为空", "empty script path"))
			continue
		}
		// Prefer a literal filename (including spaces) over a command with arguments.
		script := resolve(command)
		info, err := os.Stat(script)
		if fields := strings.Fields(command); err != nil && len(fields) > 1 {
			if !strings.ContainsRune(fields[0], filepath.Separator) {
				report(warn, name, tr("未检查非路径命令", "non-path command not checked"))
				continue
			}
			script = resolve(fields[0])
			info, err = os.Stat(script)
		}
		switch {
		case err != nil:
			report(fail, name, tr("脚本不存在或不可访问", "script missing or inaccessible"))
		case !info.Mode().IsRegular() || !doctorExecutable(script):
			report(fail, name, tr("脚本不可执行", "script is not executable"))
		default:
			report(pass, name, tr("脚本可执行", "script is executable"))
		}
	}
	return lines, ok
}

// Use an explicit path so a bare script name never falls back to PATH.
func doctorExecutable(script string) bool {
	path, err := filepath.Abs(script)
	if err != nil {
		return false
	}
	_, err = exec.LookPath(path)
	return err == nil
}

func projectChecks(root string, en bool) ([]string, bool) {
	lines, ok := doctorLocal(root, en)
	if ok {
		b := bootstrap{root: root, en: en}
		data, e := os.ReadFile(filepath.Join(root, ".noodle.toml"))
		if e == nil {
			e = b.readiness(data)
		}
		if e != nil {
			ok = false
			lines = append(lines, b.tr("[错误] 派发条件 ", "[ERROR] Dispatch readiness ")+e.Error())
		}
	}
	out := append([]string{fmt.Sprintf("── %q ──", root)}, lines...)
	status, ready := tui.DoctorStatus(root)
	return append(out, status...), ok && ready
}
