// LazyNoodle connects to an already-running local Noodle instance.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	noodle "lazynoodle"
	"lazynoodle/tui"
)

func language(lang string) (bool, error) {
	if lang == "" || lang == "auto" {
		for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
			if val := os.Getenv(key); val != "" {
				return !strings.HasPrefix(strings.ToLower(val), "zh"), nil
			}
		}
		return true, nil
	}
	switch strings.ToLower(lang) {
	case "zh", "zh-cn", "zh-hans":
		return false, nil
	case "en", "en-us":
		return true, nil
	}
	return false, fmt.Errorf("use --lang en, zh or auto / 请指定 en、zh 或 auto")
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	doctor := len(os.Args) > 1 && os.Args[1] == "doctor"
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "factory" {
		return inspectFactory(args[1:], os.Stdout)
	}
	if len(args) > 0 && args[0] == "work" {
		return tui.WorkCommand(args[1:], os.Stdout)
	}
	if len(args) > 0 && args[0] == "verify" {
		return runVerify(args[1:])
	}
	if len(args) > 0 && args[0] == "check-update" {
		return runUpdateCheck(args[1:])
	}
	if len(args) > 0 && (args[0] == "init" || args[0] == "up") {
		return runBootstrap(args)
	}
	if len(args) > 0 && args[0] == "resume" {
		root, studio, err := tui.LastProject()
		if err != nil {
			return err
		}
		if len(args) != 1 {
			return errors.New("usage: lazynoodle resume")
		}
		args = []string{"--project-dir", root, fmt.Sprintf("--v2=%t", studio)}
	}
	if len(args) > 0 && args[0] == "templates" {
		return runTemplates(args[1:])
	}
	if len(args) > 0 && args[0] == "projects" {
		return runProjects(args[1:])
	}
	if len(args) > 0 && args[0] == "adapter" {
		return runAdapter(args[1:], os.Stdin, os.Stdout)
	}
	github := flag.String("github", "", "Open an issue or pull URL as an unsent draft / 将 Issue 或 PR 链接导入草稿")
	guide := len(args) > 0 && args[0] == "guide"
	demo := len(args) > 0 && args[0] == "demo"
	wizard := len(args) > 0 && args[0] == "welcome"
	settings := len(args) > 0 && args[0] == "settings"
	if doctor || guide || demo || wizard || settings {
		args = args[1:]
	}
	studio := flag.Bool("v2", false, "Five workspaces / 五工作区布局")
	lang := flag.String("lang", os.Getenv("LAZYNOODLE_LANG"), "UI language / 界面语言 (auto, en, zh)")
	worker := flag.String("team-worker", "", "Internal team worker ID")
	var projects []string
	flag.Func("project-dir", "Noodle root, repeat for F6 and Ctrl+O / 可重复指定项目", func(v string) error {
		d, e := filepath.Abs(v)
		if !slices.Contains(projects, d) {
			projects = append(projects, d)
		}
		return e
	})
	branches := flag.Bool("branches", false, "Include merged task branches with --clean-merged / 同时清理已合并的任务分支")
	cleanup := flag.Bool("clean-merged", false, "Preview clean merged worktrees / 预览可清理工作树")
	apply := flag.Bool("apply", false, "Remove eligible worktrees with --clean-merged / 执行清理")
	ver := flag.Bool("version", false, "Show version / 查看版本")
	flag.BoolVar(&tui.RetryOnce, "retry-once", false, "Retry newly submitted failed orders once while attached")
	flag.StringVar(&tui.Fallback, "fallback", "", "With --retry-once, send a failed prompt to codex, claude or agy")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "lazynoodle [settings | welcome | demo | guide | doctor] [options]\n  init    Configure a supervised project / 初始化项目\n  up      Start or attach / 启动或连接调度器\n  factory inspect FILE  Read-only factory preview / 只读预览\n  work    Persistent work pool / 工单池\n  verify  Local acceptance checks / 项目验收\n  check-update  Check GitHub releases / 检查更新\n  resume  Reopen last project / 恢复上次项目\n  templates list | import FILE | export FILE / 工作流模板\n  projects [DIR] Project hub / 项目中心\n  adapter  AGY transport for a custom executable / 自定义执行者\n  settings Edit defaults / 偏好设置\n  welcome Interactive setup menu / 启动向导\n  demo    Offline sample dashboard / 离线示例看板\n  guide   Offline quick start / 离线入门\n  doctor  Read-only diagnostics / 只读诊断")
		flag.PrintDefaults()
	}
	if err := flag.CommandLine.Parse(args); err != nil {
		return err
	}
	if *branches && !*cleanup {
		return errors.New("--branches requires --clean-merged")
	}
	if tui.Fallback != "" && (!tui.RetryOnce || (tui.Fallback != "codex" && tui.Fallback != "agy" && tui.Fallback != "claude")) {
		return fmt.Errorf("--fallback requires --retry-once and codex, claude or agy")
	}
	if *ver {
		fmt.Println("LazyNoodle", noodle.Version())
		return nil
	}
	en, err := language(*lang)
	if err != nil {
		return err
	}
	tui.SetEnglish(en)
	if flag.NArg() != 0 {
		return fmt.Errorf("usage: lazynoodle [settings | welcome | demo | guide | doctor] [--lang en|zh] [--project-dir DIR]")
	}
	if *github != "" && (settings || demo || wizard || guide || doctor || *worker != "" || *cleanup || len(projects) > 1 || tui.RetryOnce) {
		return errors.New("--github requires one live dashboard / GitHub 草稿仅支持单项目看板")
	}
	if demo {
		if *apply || *cleanup || *worker != "" || tui.RetryOnce || len(projects) != 0 {
			return fmt.Errorf("usage: lazynoodle demo [--v2] [--lang en|zh]")
		}
		board := tui.NewDemo(*studio)
		if !interactive() {
			fmt.Println(ansi.Strip(board.View().Content))
			return nil
		}
		_, err = tea.NewProgram(board).Run()
		return err
	}
	if guide {
		if *studio || *apply || *cleanup || *worker != "" || tui.RetryOnce || len(projects) != 0 {
			return fmt.Errorf("usage: lazynoodle guide [--lang en|zh]")
		}
		fmt.Println(startGuide(en))
		return nil
	}
	if settings && (*apply || *cleanup || *worker != "" || tui.RetryOnce || len(projects) != 0 || *studio) {
		return fmt.Errorf("usage: lazynoodle settings [--lang en|zh]")
	}
	if wizard {
		if *apply || *cleanup || *worker != "" || tui.RetryOnce || len(projects) != 0 {
			return fmt.Errorf("usage: lazynoodle welcome [--v2] [--lang en|zh]")
		}
		if !interactive() {
			if en {
				return fmt.Errorf("welcome requires an interactive terminal. Try lazynoodle guide")
			}
			return fmt.Errorf("向导需要交互终端，可运行 lazynoodle guide 查看入门说明")
		}
	}
	implicitRoot := len(projects) == 0
	if implicitRoot {
		d, e := os.Getwd()
		if e != nil {
			return e
		}
		projects = []string{d}
	}
	if doctor && (*studio || *apply || *cleanup || *worker != "" || tui.RetryOnce) {
		return fmt.Errorf("doctor only accepts --lang and --project-dir")
	}
	if *apply && !*cleanup {
		return fmt.Errorf("--apply requires --clean-merged")
	}
	if *cleanup {
		if len(projects) != 1 {
			return fmt.Errorf("specify exactly one project")
		}
		return cleanTasks(projects[0], *apply, *branches)
	}
	tui.MultipleProjects = len(projects) > 1
	if err = tui.LoadPreferences(); err != nil {
		return err
	}
	var prefs tui.Defaults
	preferred := tui.PreferredLanguage
	if !doctor && *worker == "" {
		prefs, err = tui.ReadDefaults()
		if err != nil {
			return err
		}
		if !settings {
			if err = tui.LoadTemplates(); err != nil {
				return err
			}
			if err = prefs.ApplyAppearance(); err != nil {
				return err
			}
		}
		if prefs.Language != "" {
			preferred = prefs.Language
		}
		explicitLayout := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "v2" {
				explicitLayout = true
			}
		})
		if !explicitLayout {
			*studio = prefs.Studio
		}
	}
	if *lang == "" && preferred != "" {
		en, err = language(preferred)
		if err != nil {
			return err
		}
		tui.SetEnglish(en)
	}
	if settings {
		if !interactive() {
			if en {
				return fmt.Errorf("settings requires an interactive terminal")
			}
			return fmt.Errorf("设置需要交互终端")
		}
		panel, e := tui.NewSettings()
		if e != nil {
			return e
		}
		_, e = tea.NewProgram(panel).Run()
		return e
	}
	if doctor {
		failed := false
		for _, root := range projects {
			lines, ok := projectChecks(root, en)
			for _, line := range lines {
				fmt.Println(line)
			}
			if !ok {
				failed = true
			}
		}
		if failed {
			if en {
				return fmt.Errorf("critical checks failed")
			}
			return fmt.Errorf("关键检查未通过")
		}
		return nil
	}
	if *worker != "" {
		var cfg connectionConfig
		if err = readProjectConfig(projects[0], &cfg, en); err != nil {
			return err
		}
		if err = cfg.validate(en); err != nil {
			return err
		}
		return tui.RunTeamWorker(filepath.Join(projects[0], ".noodle"), *worker, cfg.Server.Port)
	}
	if *github == "" && implicitRoot && !tui.RetryOnce && interactive() && (wizard || needsWelcome(projects[0])) {
		return runWelcome(projects[0], en, *studio, prefs)
	}
	drafts := tui.Drafts{}
	return cycleProjects(projects, func(root string, skipped int) (string, error) {
		url := *github
		*github = ""
		return attachDraft(root, en, skipped, drafts, projects, *studio, prefs, url)
	})
}

// Always start on the requested project. Only an explicit switch may skip
// offline schedulers. Stop after a full pass if all have disconnected.
const nextProject = "next"

func cycleProjects(projects []string, open func(string, int) (string, error)) error {
	switching := false
	fallback := -1
	var failures []error
	for i := 0; ; i = (i + 1) % len(projects) {
		next, err := open(projects[i], len(failures))
		if err != nil {
			if !switching {
				return err
			}
			failures = append(failures, fmt.Errorf("%s: %w", projects[i], err))
			if fallback >= 0 {
				// A direct target might disappear after the last refresh.
				// Return to the source board instead of silently opening another.
				i = fallback - 1
				fallback = -1
				continue
			}
			if len(failures) == len(projects) {
				return errors.Join(failures...)
			}
			continue
		}
		if next == "" {
			return nil
		}
		fallback = -1
		if next != nextProject {
			fallback = i
			idx := slices.Index(projects, next)
			if idx < 0 {
				return fmt.Errorf("unknown project %q", next)
			}
			i = idx - 1
		}
		switching = true
		failures = nil
	}
}

func attach(root string, en bool, skipped int, drafts tui.Drafts, projects []string, studio bool, prefs tui.Defaults) (string, error) {
	return attachDraft(root, en, skipped, drafts, projects, studio, prefs, "")
}
func attachDraft(root string, en bool, skipped int, drafts tui.Drafts, projects []string, studio bool, prefs tui.Defaults, url string) (string, error) {
	var err error
	var cfg connectionConfig
	if err = readProjectConfig(root, &cfg, en); err != nil {
		return "", err
	}
	if err = cfg.validate(en); err != nil {
		return "", err
	}
	if !interactive() {
		if en {
			return "", fmt.Errorf("an interactive terminal is required")
		}
		return "", fmt.Errorf("请在交互终端内运行")
	}
	dir := filepath.Join(root, ".noodle")
	client, err := tui.Attach(dir, cfg.Server.Port)
	if err != nil {
		return "", fmt.Errorf("%w\n→ lazynoodle doctor", err)
	}
	tui.Configure(prefs.Route(cfg.Routing.Defaults.Provider, cfg.Routing.Defaults.Model))
	board := tui.NewWorkspace(tui.Options{RuntimeDir: dir, Client: client})
	board.ProjectRoots = projects
	if studio {
		board.EnableStudio()
	} else {
		board.ShowWorkflow()
	}
	board.RestoreView()
	board.UpdateNotice = cachedUpdate(en)
	board.SkippedProjects = skipped
	board.LoadDraft(drafts)
	if url != "" {
		if err = openGitHubDraft(&board, url, en); err != nil {
			return "", err
		}
	}
	noteProject(root)
	result, err := tea.NewProgram(board).Run()
	if err != nil {
		return "", err
	}
	w, ok := result.(tui.Workspace)
	if ok {
		if e := w.SaveView(); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	}
	if ok && w.NextProject {
		w.SaveDraft(drafts)
		if w.TargetProject != "" {
			return w.TargetProject, nil
		}
		return nextProject, nil
	}
	return "", nil
}
