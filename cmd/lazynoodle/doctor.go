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
	blockers := 0
	ok := true
	report := func(level, name, detail string) {
		line := fmt.Sprintf("[%s] %s %s", level, name, detail)
		if level == fail {
			lines = slices.Insert(lines, blockers, line)
			blockers++
			ok = false
			return
		}
		lines = append(lines, line)
	}

	physical, err := filepath.EvalSymlinks(root)
	if err != nil {
		physical = root
	}
	b := bootstrap{root: physical, en: en}
	for _, name := range []string{"git", "lsof", "noodle", "codex", "claude", "agy"} {
		if path := b.tool(name); path != "" {
			report(pass, name, fmt.Sprintf("%q", path))
		} else if name == "git" || name == "lsof" || name == "noodle" {
			report(fail, name, tr("请在项目外安装并检查 PATH", "install outside this project and check PATH"))
		} else {
			report(warn, name, tr("未找到可选执行者", "optional provider not found"))
		}
	}

	info, err := os.Lstat(filepath.Join(root, ".git"))
	switch {
	case err == nil && info.IsDir():
		report(pass, ".git", tr("目录存在", "directory present"))
	case err == nil && info.Mode().IsRegular():
		report(pass, ".git", tr("工作树文件存在", "worktree file present"))
	default:
		report(fail, ".git", tr("请进入 Git 根目录，或运行 lazynoodle demo 离线体验", "open the Git root or try lazynoodle demo offline"))
	}

	// Never print decoder errors, which may include raw configuration values.
	var cfg struct {
		connectionConfig
		Server struct {
			Port    int
			Enabled *bool
		}
		Mode     string
		Adapters struct {
			Backlog struct {
				Scripts map[string]string
			}
		}
	}
	const config = ".noodle.toml"
	path := filepath.Join(root, config)
	if fi, e := os.Lstat(path); os.IsNotExist(e) {
		detail := tr("请先进入 Git 项目根目录", "open a Git project root first")
		if err == nil && (info.IsDir() || info.Mode().IsRegular()) {
			detail = tr("缺少配置。在可信项目中运行 lazynoodle init 仅创建配置，或用 lazynoodle up 逐步启动", "missing config. In a trusted project use lazynoodle init for setup only or lazynoodle up for guided startup")
		}
		report(fail, config, detail)
		return lines, false
	} else if e != nil || !fi.Mode().IsRegular() {
		report(fail, config, tr("请检查文件类型及读取权限，启动向导不支持符号链接", "check file type and permissions. Setup requires a regular file, not a symlink"))
		return lines, false
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		report(fail, config, tr("检查读取权限、TOML 语法和字段类型", "Check read access, TOML syntax and field types"))
		return lines, false
	}
	cfg.connectionConfig.Server.Port = cfg.Server.Port
	if err := cfg.validate(en); err != nil {
		report(fail, config, err.Error())
		return lines, false
	}
	report(pass, config, tr("解析成功", "parsed successfully"))
	if cfg.Server.Enabled != nil && !*cfg.Server.Enabled {
		report(warn, "server.enabled", tr("托管启动需要 true", "managed startup requires true"))
	}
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
			lines = slices.Insert(lines, 0, b.tr("[错误] 派发条件 ", "[ERROR] Dispatch readiness ")+e.Error())
		}
	}
	out := []string{fmt.Sprintf("── %q ──", root)}
	if fi, e := os.Lstat(filepath.Join(root, ".noodle.toml")); e != nil || !fi.Mode().IsRegular() {
		return append(out, lines...), false
	}
	status, ready := tui.DoctorStatus(root)
	if len(status) > 0 {
		out = append(out, status[0])
		status = status[1:]
	}
	return append(append(out, lines...), status...), ok && ready
}
