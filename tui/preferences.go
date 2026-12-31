package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/BurntSushi/toml"
)

var sidebarPercent = 35
var bindings = map[string]string{}
var defaults = map[string]string{"new": "n", "logs": "l", "search": "/", "diff": "d", "previous": "[", "next": "]", "help": "?"}

func shortcut(k string) string {
	if s, ok := bindings[k]; ok {
		return s
	}
	return k
}
func shortcutHints(s string) string {
	for key, base := range bindings {
		s = strings.ReplaceAll(s, base+" ", key+" ")
	}
	return s
}

// Load preferences only from the user's config directory, never the project.
func LoadPreferences() error {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return e
		}
		dir = filepath.Join(home, ".config")
	}
	var c struct {
		Width int `toml:"sidebar_percent"`
		Theme map[string]string
		Keys  map[string]string
	}
	meta, err := toml.DecodeFile(filepath.Join(dir, "noodle", "tui.toml"), &c)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(meta.Undecoded()) > 0 {
		return fmt.Errorf("未知 TUI 配置 %v", meta.Undecoded())
	}
	if c.Width != 0 && (c.Width < 28 || c.Width > 45) {
		return fmt.Errorf("sidebar_percent 应为 28 到 45")
	}
	keys := map[string]string{}
	for name, k := range c.Keys {
		base, ok := defaults[name]
		if !ok || len(k) != 1 || k[0] < 33 || k[0] > 126 || keys[k] != "" || k != base && strings.Contains("0123456789wqpnljkhgGmcxed[]/+?=`", k) {
			return fmt.Errorf("快捷键无效或冲突 %s", name)
		}
		keys[k] = base
	}
	for name, v := range c.Theme {
		if (name != "focus" && name != "accent" && name != "selection") || !regexp.MustCompile("^#[0-9A-Fa-f]{6}$").MatchString(v) {
			return fmt.Errorf("主题颜色无效 %s", name)
		}
	}
	if c.Width != 0 {
		sidebarPercent = c.Width
	}
	bindings = keys
	for name, v := range c.Theme {
		switch name {
		case "focus":
			theme.Success = lipgloss.Color(v)
		case "accent":
			blue = blue.Foreground(lipgloss.Color(v))
		case "selection":
			selectedRow = selectedRow.Background(lipgloss.Color(v))
		}
	}
	return nil
}
