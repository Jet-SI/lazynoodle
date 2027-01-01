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
	dir, lang         string
	studio, layoutSet bool
}

func parseProjects(args []string) (projectOptions, error) {
	opt := projectOptions{dir: "."}
	flags := flag.NewFlagSet("lazynoodle projects", flag.ContinueOnError)
	flags.StringVar(&opt.lang, "lang", os.Getenv("LAZYNOODLE_LANG"), "Language / 语言 (en, zh, auto)")
	flags.BoolVar(&opt.studio, "v2", false, "Five workspaces / 五工作区布局")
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
			return opt, errors.New("usage: lazynoodle projects [DIR] [--lang en|zh|auto] [--v2]")
		}
	}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "v2" {
			opt.layoutSet = true
		}
	})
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
	if !opt.layoutSet {
		opt.studio = prefs.Studio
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
	if !interactive() {
		if en {
			return errors.New("projects requires an interactive terminal")
		}
		return errors.New("项目中心需要交互终端")
	}
	hub, err := tui.NewProjectHub(opt.dir)
	if err != nil {
		return err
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
	return cycleProjects(roots, func(root string, skipped int) (string, error) {
		if err := tui.CheckProjectTarget(root); err != nil {
			return "", err
		}
		return attach(root, en, skipped, drafts, roots, opt.studio, prefs)
	})
}
