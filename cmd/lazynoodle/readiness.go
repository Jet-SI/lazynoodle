package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/BurntSushi/toml"
)

const manualHeader = "# LazyNoodle manual queue v1\n"

type dispatchConfig struct {
	Routing struct{ Defaults struct{ Provider string } }
	Skills  struct{ Paths []string }
	Runtime struct{ Default string }
	Agents  map[string]struct {
		Path string
		Args []string
	}
}

func (b bootstrap) readiness(data []byte) error {
	var c dispatchConfig
	if _, err := toml.Decode(string(data), &c); err != nil {
		return errors.New(b.tr("派发配置无效", "Invalid dispatch settings"))
	}
	provider := c.Routing.Defaults.Provider
	if provider == "" {
		provider = "claude"
	}
	var problems []error
	if (provider != "claude" && provider != "codex" && provider != "agy") || b.tool(provider) == "" {
		problems = append(problems, errors.New(b.tr("检查 routing.defaults.provider 和本机 CLI（默认 claude）", "Check routing.defaults.provider and local CLI (default claude)")))
	}
	if c.Skills.Paths == nil {
		c.Skills.Paths = []string{".agents/skills"}
	}
	for _, name := range []string{"schedule", "execute"} {
		found := false
		for _, dir := range c.Skills.Paths {
			if strings.HasPrefix(dir, "~/") {
				home, _ := os.UserHomeDir()
				dir = filepath.Join(home, dir[2:])
			}
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(b.root, dir)
			}
			path := filepath.Join(dir, name, "SKILL.md")
			if fi, e := os.Stat(path); e == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
				found = true
				break
			}
		}
		if !found {
			problems = append(problems, fmt.Errorf(b.tr("请在 skills.paths 中补齐 %s/SKILL.md", "Missing %s/SKILL.md in skills.paths"), name))
		}
	}
	return errors.Join(problems...)
}

func (b bootstrap) initialize(path string) error {
	provider := "claude"
	if b.tool("codex") != "" {
		provider = "codex"
	} else if b.tool("claude") == "" {
		return errors.New(b.tr("请先安装 Codex 或 Claude Code", "Install Codex or Claude Code first"))
	}
	config := manualHeader + bootstrapConfig + "[routing.defaults]\nprovider = \"" + provider + "\"\nmodel = \"default\"\n[skills]\npaths = [\".noodle/skills\"]\n"
	var created []string
	done := false
	defer func() {
		if !done {
			for _, p := range created {
				_ = os.Remove(p)
			}
		}
	}()
	write := func(p, s string) error {
		f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		created = append(created, p)
		_, e = f.WriteString(s)
		return errors.Join(e, f.Close())
	}
	for _, name := range []string{"schedule", "execute"} {
		dir := b.root
		for _, part := range []string{".noodle", "skills", name} {
			dir = filepath.Join(dir, part)
			if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
				return err
			}
			if info, e := os.Lstat(dir); e != nil || !info.IsDir() {
				return fmt.Errorf("unsafe skill directory %q", dir)
			}
		}
		body := "Only execute the explicitly queued task in the assigned worktree. Test changes and commit there. Never merge, push or publish."
		if name == "schedule" {
			body = "Manual queue only. Never invent work, edit files or add orders."
		}
		p := filepath.Join(dir, "SKILL.md")
		if info, e := os.Lstat(p); e == nil && info.Mode().IsRegular() && info.Size() > 0 {
			continue
		}
		if err := write(p, "---\nname: "+name+"\ndescription: Manual queue "+name+"\nschedule: Only on explicit operator request\n---\n\n"+body+"\n"); err != nil {
			return err
		}
	}
	if err := write(path, config); err != nil {
		return err
	}
	done = true
	return nil
}

// Run only after startup consent. Keep runtime artifacts out of tracked files.
func (b bootstrap) prepareGit() error {
	bin := b.tool("git")
	if bin == "" {
		return errors.New("git unavailable")
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Dir = b.root
		for _, v := range os.Environ() {
			if !strings.HasPrefix(v, "GIT_") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		out, e := cmd.Output()
		return strings.TrimSpace(string(out)), e
	}
	top, e := run("rev-parse", "--show-toplevel")
	if e != nil || top != b.root {
		return errors.New(b.tr("请使用 Git 根目录", "Use the Git root"))
	}
	if _, e = run("rev-parse", "--verify", "HEAD"); e != nil {
		return errors.New(b.tr("请先创建初始提交", "Create an initial commit first"))
	}
	wt := filepath.Join(b.root, ".worktrees")
	if e = os.Mkdir(wt, 0700); e != nil && !os.IsExist(e) {
		return e
	}
	if fi, err := os.Lstat(wt); err != nil || !fi.IsDir() {
		return errors.New("unsafe .worktrees")
	}
	var missing []string
	for _, p := range []string{".worktrees", ".noodle", ".noodle.toml"} {
		if _, e := run("check-ignore", "-q", "--no-index", p); e != nil {
			missing = append(missing, "/"+p)
		}
	}
	if len(missing) > 0 {
		path, err := run("rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
		if err != nil {
			return err
		}
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if fi, e := os.Lstat(path); e == nil && !fi.Mode().IsRegular() {
			return errors.New("unsafe Git exclude file")
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, 0600)
		if err != nil {
			return err
		}
		_, err = f.WriteString("\n# LazyNoodle\n" + strings.Join(missing, "\n") + "\n")
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	if _, e := run("check-ignore", "-q", ".worktrees"); e != nil {
		return errors.New(b.tr("请检查 .worktrees 忽略规则", "Check .worktrees ignore rules"))
	}
	if status, e := run("status", "--porcelain"); e != nil || status != "" {
		return errors.New(b.tr("请先处理 Git 工作区改动", "Resolve Git working tree changes before starting"))
	}
	return nil
}
