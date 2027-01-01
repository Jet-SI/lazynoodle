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

	"golang.org/x/term"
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
	guide := len(args) > 0 && args[0] == "guide"
	if doctor || guide {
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
	cleanup := flag.Bool("clean-merged", false, "Preview clean merged worktrees / 预览可清理工作树")
	apply := flag.Bool("apply", false, "Remove eligible worktrees with --clean-merged / 执行清理")
	ver := flag.Bool("version", false, "Show version / 查看版本")
	flag.BoolVar(&tui.RetryOnce, "retry-once", false, "Retry newly submitted failed orders once while attached")
	flag.StringVar(&tui.Fallback, "fallback", "", "With --retry-once, send a failed prompt to codex, claude or agy")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "lazynoodle [guide | doctor] [options]\n  guide   Offline quick start / 离线入门\n  doctor  Read-only diagnostics / 只读诊断")
		flag.PrintDefaults()
	}
	if err := flag.CommandLine.Parse(args); err != nil {
		return err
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
		return fmt.Errorf("usage: lazynoodle [guide | doctor] [--lang en|zh] [--project-dir DIR]")
	}
	if guide {
		if *apply || *cleanup || *worker != "" || tui.RetryOnce || len(projects) != 0 {
			return fmt.Errorf("usage: lazynoodle guide [--lang en|zh]")
		}
		fmt.Println(startGuide(en))
		return nil
	}
	if len(projects) == 0 {
		d, e := os.Getwd()
		if e != nil {
			return e
		}
		projects = []string{d}
	}
	if doctor && (*apply || *cleanup || *worker != "" || tui.RetryOnce) {
		return fmt.Errorf("doctor only accepts --lang and --project-dir")
	}
	if *apply && !*cleanup {
		return fmt.Errorf("--apply requires --clean-merged")
	}
	if *cleanup {
		if len(projects) != 1 {
			return fmt.Errorf("specify exactly one project")
		}
		return cleanMerged(projects[0], *apply)
	}
	tui.MultipleProjects = len(projects) > 1
	if err = tui.LoadPreferences(); err != nil {
		return err
	}
	if *lang == "" && tui.PreferredLanguage != "" {
		en, err = language(tui.PreferredLanguage)
		if err != nil {
			return err
		}
		tui.SetEnglish(en)
	}
	if doctor {
		failed := false
		for _, root := range projects {
			fmt.Printf("── %q ──\n", root)
			lines, ok := doctorLocal(root, en)
			for _, line := range lines {
				fmt.Println(line)
			}
			if !ok {
				failed = true
			}
			for _, line := range tui.DoctorStatus(root) {
				fmt.Println(line)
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
		var cfg struct{ Server struct{ Port int } }
		if err = readProjectConfig(projects[0], &cfg, en); err != nil {
			return err
		}
		return tui.RunTeamWorker(filepath.Join(projects[0], ".noodle"), *worker, cfg.Server.Port)
	}
	drafts := tui.Drafts{}
	return cycleProjects(projects, func(root string, skipped int) (string, error) {
		return attach(root, en, skipped, drafts, projects, *studio)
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

func attach(root string, en bool, skipped int, drafts tui.Drafts, projects []string, studio bool) (string, error) {
	var err error
	var cfg struct {
		Server  struct{ Port int }
		Routing struct {
			Defaults struct{ Provider, Model string }
		}
	}
	cfg.Routing.Defaults.Provider = "codex"
	cfg.Routing.Defaults.Model = "default"
	if err = readProjectConfig(root, &cfg, en); err != nil {
		return "", err
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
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
	tui.Configure(cfg.Routing.Defaults.Provider, cfg.Routing.Defaults.Model)
	board := tui.NewWorkspace(tui.Options{RuntimeDir: dir, Client: client})
	board.ProjectRoots = projects
	if studio {
		board.EnableStudio()
	} else {
		board.ShowWorkflow()
	}
	board.SkippedProjects = skipped
	board.LoadDraft(drafts)
	result, err := tea.NewProgram(board).Run()
	if err != nil {
		return "", err
	}
	w, ok := result.(tui.Workspace)
	if ok && w.NextProject {
		w.SaveDraft(drafts)
		if w.TargetProject != "" {
			return w.TargetProject, nil
		}
		return nextProject, nil
	}
	return "", nil
}
