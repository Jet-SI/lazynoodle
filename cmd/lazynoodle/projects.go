package main

import (
	"errors"
	"flag"
	"os"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/tui"
)

// History is best effort. Never interrupt a connected board on a write error.
func noteProject(root string) { _ = tui.NoteProject(root) }

type projectOptions struct {
	accounts, usage, routes string
	dir, lang, snapshot     string
	json                    bool
}

func parseProjects(args []string) (projectOptions, error) {
	opt := projectOptions{dir: "."}
	flags := flag.NewFlagSet("lazynoodle projects", flag.ContinueOnError)
	flags.StringVar(&opt.routes, "routes", "", "Edit account routes (absolute TOML path) / 编辑账号路由配置")
	flags.StringVar(&opt.accounts, "accounts", "", "OpenFactory accounts --json snapshot / 额度快照")
	flags.StringVar(&opt.usage, "usage", "", "OpenFactory usage --json snapshot / 用量快照")
	flags.BoolVar(&opt.json, "json", false, "Read once / 输出项目和任务快照")
	flags.StringVar(&opt.snapshot, "openfactory", "", "OpenFactory needs --json file / 待办快照文件")
	flags.StringVar(&opt.lang, "lang", os.Getenv("LAZYNOODLE_LANG"), "Language / 语言 (en, zh, auto)")
	// FlagSet stops at DIR. Parse any remaining options separately.
	if err := flags.Parse(args); err != nil {
		return opt, err
	}
	if flags.NArg() > 0 {
		opt.dir = flags.Arg(0)
		if err := flags.Parse(flags.Args()[1:]); err != nil {
			return opt, err
		}
		if flags.NArg() != 0 {
			return opt, errors.New("usage: lazynoodle projects [DIR] [--json] [--openfactory FILE] [--accounts FILE] [--routes FILE] [--usage FILE] [--lang en|zh|auto]")
		}
	}
	return opt, nil
}

// args excludes the projects subcommand.
func runProjects(args []string) error {
	opt, err := parseProjects(args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	en, err := language(opt.lang)
	if err != nil {
		return err
	}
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
	if opt.lang == "" {
		preferred := prefs.Language
		if preferred == "" {
			preferred = tui.PreferredLanguage
		}
		en, err = language(preferred)
		if err != nil {
			return err
		}
		tui.SetEnglish(en)
	}
	hub, err := tui.NewProjectHub(opt.dir)
	if err != nil {
		return err
	}
	if opt.snapshot != "" {
		if err = hub.ImportNeeds(opt.snapshot); err != nil {
			return err
		}
	}
	if opt.routes != "" {
		if opt.json {
			return errors.New("--routes requires interactive mode / 路由编辑仅供交互模式")
		}
		if err = configureRoutes(hub, &opt); err != nil {
			return err
		}
	}
	if opt.accounts != "" || opt.usage != "" {
		if opt.json {
			return errors.New("accounts / usage require interactive mode / 账号和用量仅供交互查看")
		}
		if err = hub.ImportResources(opt.accounts, opt.usage); err != nil {
			return err
		}
	}
	if opt.json {
		return hub.WriteJSON(os.Stdout)
	}
	if !interactive() {
		if en {
			return errors.New("projects requires an interactive terminal")
		}
		return errors.New("项目中心需要交互终端")
	}
	if _, err = tea.NewProgram(hub).Run(); err != nil {
		return err
	}
	roots := hub.Projects()
	if len(roots) == 0 {
		return nil
	}
	// F6 allows explicit selection. Never blindly cycle into a discovered directory.
	tui.MultipleProjects = false
	drafts := tui.Drafts{}
	target := hub.Target()
	return cycleProjects(roots, func(root string, skipped int) (string, error) {
		if err := tui.CheckProjectTarget(root); err != nil {
			return "", err
		}
		current := target
		target = nil
		return attachDraft(root, en, skipped, drafts, roots, prefs, "", current)
	})
}
