package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/BurntSushi/toml"
	"lazynoodle/tui"
)

const bootstrapConfig = "mode = \"supervised\"\n[server]\nenabled = true\n"

type bootstrap struct {
	routes  string
	root    string
	en      bool
	in      *bufio.Reader
	out     io.Writer
	probe   func(string, int) (*tui.Client, error)
	board   func(context.Context, *tui.Client, connectionConfig) error
	timeout time.Duration
}

func (b bootstrap) tr(zh, en string) string {
	if b.en {
		return en
	}
	return zh
}

// args includes the subcommand. Keep these flags independent of main's FlagSet.
func runBootstrap(args []string) error {
	usage := errors.New("usage / 用法: lazynoodle init|up [--project-dir DIR] [--lang zh|en|auto]")
	if len(args) == 0 || (args[0] != "init" && args[0] != "up") {
		return usage
	}
	up := args[0] == "up"
	fs := flag.NewFlagSet("lazynoodle "+args[0], flag.ContinueOnError)
	lang := fs.String("lang", os.Getenv("LAZYNOODLE_LANG"), "Language / 语言")
	root := ""
	routes := ""
	if up {
		fs.Func("routes", "Trusted account routes TOML (absolute path) / 账号路由配置绝对路径", func(path string) error {
			if routes != "" || !filepath.IsAbs(path) {
				return errors.New("--routes requires one absolute path / 请提供一个绝对路径")
			}
			routes = path
			return nil
		})
	}
	fs.Func("project-dir", "Git root / Git 根目录", func(s string) error {
		if s == "" || root != "" {
			return usage
		}
		root = s
		return nil
	})
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return usage
	}
	en, err := language(*lang)
	if err != nil {
		return err
	}
	b := bootstrap{routes: routes, en: en, in: bufio.NewReader(os.Stdin), out: os.Stdout, probe: tui.Attach, timeout: 20 * time.Second}
	if !interactive() {
		return errors.New(b.tr("请在交互终端运行", "An interactive terminal is required"))
	}
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	b.root, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	if up {
		tui.SetEnglish(en)
		if err = tui.LoadPreferences(); err != nil {
			return err
		}
		prefs, err := tui.ReadDefaults()
		if err != nil {
			return err
		}
		if err = tui.LoadTemplates(); err != nil {
			return err
		}
		if err = prefs.ApplyAppearance(); err != nil {
			return err
		}
		if *lang == "" {
			preferred := prefs.Language
			if preferred == "" {
				preferred = tui.PreferredLanguage
			}
			b.en, err = language(preferred)
			if err != nil {
				return err
			}
			tui.SetEnglish(b.en)
		}
		b.board = func(ctx context.Context, c *tui.Client, cfg connectionConfig) error {
			tui.Configure(prefs.Route(cfg.Routing.Defaults.Provider, cfg.Routing.Defaults.Model))
			w := tui.NewWorkspace(tui.Options{RuntimeDir: filepath.Join(b.root, ".noodle"), Client: c})
			w.OwnsScheduler = ctx.Done() != nil
			w.ProjectRoots = []string{b.root}
			noteProject(b.root)
			w.RestoreView()
			w.UpdateNotice = cachedUpdate(b.en)
			result, err := tea.NewProgram(w, tea.WithContext(ctx)).Run()
			if final, ok := result.(tui.Workspace); ok && err == nil {
				return final.SaveView()
			}
			return err
		}
	}
	return b.run(up)
}

func (b bootstrap) confirm(question string) (bool, error) {
	if _, err := fmt.Fprint(b.out, question, " [y/N] "); err != nil {
		return false, err
	}
	line, err := b.in.ReadString('\n')
	if err != nil && err != io.EOF {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "是":
		if err == nil {
			return true, nil
		}
	}
	fmt.Fprintln(b.out, b.tr("已取消。", "Cancelled."))
	return false, nil
}

// Never resolve a project-local executable as a bootstrap tool.
func (b bootstrap) tool(name string) string {
	p, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(p) {
		return ""
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	for _, path := range []string{p, real} {
		if rel, e := filepath.Rel(b.root, path); e != nil || filepath.IsLocal(rel) {
			return ""
		}
	}
	return p
}

func (b bootstrap) run(up bool) error {
	git, err := os.Lstat(filepath.Join(b.root, ".git"))
	if err != nil || !(git.IsDir() || git.Mode().IsRegular()) {
		return errors.New(b.tr("请选择 Git 项目根目录", "Select a Git project root"))
	}
	fmt.Fprintf(b.out, "%s %q\n", b.tr("项目", "Project"), b.root)
	for _, name := range []string{"noodle", "codex", "claude", "agy"} {
		path := b.tool(name)
		if path == "" {
			path = b.tr("未找到可信路径", "no trusted path found")
		}
		fmt.Fprintf(b.out, "%s: %q\n", name, path)
	}
	path := filepath.Join(b.root, ".noodle.toml")
	fi, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err):
		ok, err := b.confirm(b.tr("创建 .noodle.toml 和 .noodle/skills（优先 Codex，其次 Claude）？", "Create .noodle.toml and .noodle/skills (Codex preferred, then Claude)?"))
		if err != nil || !ok {
			return err
		}
		if err = b.initialize(path); err != nil {
			return err
		}
		fmt.Fprintln(b.out, b.tr("已创建 .noodle.toml", "Created .noodle.toml"))
	case err != nil:
		return err
	case fi.Mode().IsRegular() && !up:
		return errors.New(b.tr("已存在 .noodle.toml，未覆盖。运行 lazynoodle doctor 检查或 lazynoodle up 启动", "Existing .noodle.toml left unchanged. Run lazynoodle doctor to check or lazynoodle up to start"))
	case !fi.Mode().IsRegular():
		return errors.New(b.tr("拒绝覆盖已有配置或使用非普通文件 .noodle.toml", "Refusing to overwrite existing config or use non-regular .noodle.toml"))
	}
	if !up {
		return nil
	}
	if b.tool("lsof") == "" {
		return errors.New(b.tr("请安装可信的 lsof", "Install a trusted lsof"))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var cfg struct {
		connectionConfig
		Mode   string
		Server struct {
			Port    int
			Enabled *bool
		}
	}
	meta, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return errors.New(b.tr("配置无效，请检查 .noodle.toml", "Invalid .noodle.toml"))
	}
	cfg.connectionConfig.Server.Port = cfg.Server.Port
	if err = cfg.validate(b.en); err != nil {
		return err
	}
	dir := filepath.Join(b.root, ".noodle")
	connect := func() (bool, error) {
		c, err := b.check(dir, cfg.Server.Port)
		if err != nil {
			return false, err
		}
		if c == nil {
			return false, nil
		}
		if b.routes != "" {
			return true, errors.New(b.tr("现有调度器无法更改账号路由", "Cannot apply routes to a running scheduler"))
		}
		fmt.Fprintln(b.out, b.tr("连接现有调度器，退出看板不会停止它。", "Attaching to existing scheduler. It stays running on exit."))
		return true, b.board(context.Background(), c, cfg.connectionConfig)
	}
	if online, err := connect(); online || err != nil {
		return err
	}
	if !meta.IsDefined("mode") || cfg.Mode != "supervised" {
		return errors.New(b.tr("仅允许启动显式 mode = \"supervised\" 的项目", "Starting requires explicit mode = \"supervised\""))
	}
	if cfg.Server.Enabled != nil && !*cfg.Server.Enabled {
		return errors.New(b.tr("请先启用 server.enabled", "Enable server.enabled before starting"))
	}
	if b.routes != "" {
		routeConfig, err := readRoutes(b.root, b.routes)
		if err != nil {
			return err
		}
		provider := cfg.Routing.Defaults.Provider
		if provider == "" {
			provider = "claude"
		}
		profile, left, err := routeConfig.selectProfile(provider, "")
		if err != nil {
			return err
		}
		fmt.Fprintf(b.out, b.tr("启动前预览 %s → %s，剩余 %.2f%%。每次调用重新选择。\n", "Preview %s → %s, %.2f%% left. Each invocation reselects.\n"), provider, profile.Name, left)
	}
	bin := b.tool("noodle")
	if bin == "" {
		return errors.New(b.tr("找不到可信的 noodle", "No trusted noodle executable found"))
	}
	// Report missing skills and providers before asking to start. Recheck under lock.
	if err = b.readiness(data); err != nil {
		return err
	}
	ok, err := b.confirm(b.tr("仅限可信项目。将准备 .worktrees 和 Git 本地排除规则。noodle start 可能运行项目脚本、派发真实任务、修改文件并产生费用。退出看板将停止本次调度器。确认启动？", "Trusted projects only. Prepare .worktrees and local Git excludes. noodle start may run project scripts, dispatch real tasks, modify files and incur charges. Exiting stops this scheduler. Start?"))
	if err != nil || !ok {
		return err
	}

	// Serialize competing wizards without creating runtime or control files.
	guard, err := os.Open(b.root)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err = syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("%s: %w", b.tr("项目忙", "Project busy"), err)
	}
	fi, err = os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return errors.New(b.tr("配置已变更", "Configuration changed"))
	}
	now, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, now) || b.tool("noodle") != bin {
		return errors.New(b.tr("配置或命令已变更，请重试", "Configuration or executable changed. Retry"))
	}
	if online, err := connect(); online || err != nil {
		return err
	}
	if err = b.readiness(data); err != nil {
		return err
	}
	return b.start(bin, dir, cfg.connectionConfig, data)
}
