// LazyNoodle connects to an already-running local Noodle instance.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/BurntSushi/toml"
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
	lang := flag.String("lang", os.Getenv("LAZYNOODLE_LANG"), "UI language / 界面语言 (auto, en, zh)")
	project := flag.String("project-dir", ".", "Noodle project root / Noodle 项目根目录")
	ver := flag.Bool("version", false, "Show version / 查看版本")
	flag.Parse()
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
		return fmt.Errorf("usage: lazynoodle [--lang en|zh] [--project-dir DIR]")
	}
	if err = os.Chdir(*project); err != nil {
		return err
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	var cfg struct {
		Server  struct{ Port int }
		Routing struct {
			Defaults struct{ Provider, Model string }
		}
	}
	cfg.Routing.Defaults.Provider = "codex"
	cfg.Routing.Defaults.Model = "default"
	if _, err = toml.DecodeFile(".noodle.toml", &cfg); err != nil {
		return err
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		if en {
			return fmt.Errorf("an interactive terminal is required")
		}
		return fmt.Errorf("请在交互终端内运行")
	}
	if err = tui.LoadPreferences(); err != nil {
		return err
	}
	dir := filepath.Join(root, ".noodle")
	client, err := tui.Attach(dir, cfg.Server.Port)
	if err != nil {
		return err
	}
	tui.Configure(cfg.Routing.Defaults.Provider, cfg.Routing.Defaults.Model)
	_, err = tea.NewProgram(tui.NewWorkspace(tui.Options{RuntimeDir: dir, Client: client})).Run()
	return err
}
