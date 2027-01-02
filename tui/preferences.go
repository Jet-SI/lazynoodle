package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/BurntSushi/toml"
)

var PreferredLanguage string
var sidebarPercent = 35
var fileKeys map[string]string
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
		if strings.HasPrefix(s, base+" ") {
			s = key + s[len(base):]
		}
		s = strings.ReplaceAll(s, " "+base+" ", " "+key+" ")
	}
	return s
}

// Load preferences only from the user's config directory, never the project.
func configDir() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "lazynoodle"), nil
}
func LoadPreferences() error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	var c struct {
		Workflows map[string]string
		Language  string
		Routing   map[string]string
		Width     int `toml:"sidebar_percent"`
		Theme     map[string]string
		Keys      map[string]string
	}
	path := filepath.Join(dir, "tui.toml")
	meta, err := toml.DecodeFile(path, &c)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf(tr("无法读取偏好配置 %q，请检查 TOML 和权限", "Cannot read preferences %q. Check TOML and permissions."), path)
	}
	if len(meta.Undecoded()) > 0 {
		return fmt.Errorf(tr("未知 TUI 配置 %v", "Unknown TUI settings: %v"), meta.Undecoded())
	}
	if c.Width != 0 && (c.Width < 28 || c.Width > 45) {
		return errors.New(tr("sidebar_percent 应为 28 到 45", "sidebar_percent must be between 28 and 45"))
	}
	for k, v := range c.Routing {
		if (k != "build" && k != "ui" && k != "test" && k != "review") || (v != "codex" && v != "claude" && v != "agy") {
			return fmt.Errorf("invalid route %s = %s", k, v)
		}
	}
	custom, err := configuredWorkflows(c.Workflows)
	if err != nil {
		return err
	}
	customWorkflows = custom
	PreferredLanguage = c.Language
	routes = c.Routing
	keys := map[string]string{}
	for name, k := range c.Keys {
		base, ok := defaults[name]
		if !ok || len(k) != 1 || k[0] < 33 || k[0] > 126 || keys[k] != "" || k != base && strings.Contains("0123456789RVfztwqpnljkhgGmcxed[]/+?=`", k) {
			return fmt.Errorf(tr("快捷键无效或冲突 %s", "Invalid or conflicting shortcut: %s"), name)
		}
		keys[k] = base
	}
	for name, v := range c.Theme {
		if (name != "focus" && name != "accent" && name != "selection") || !regexp.MustCompile("^#[0-9A-Fa-f]{6}$").MatchString(v) {
			return fmt.Errorf(tr("主题颜色无效 %s", "Invalid theme color: %s"), name)
		}
	}
	if c.Width != 0 {
		sidebarPercent = c.Width
	}
	fileKeys = keys
	bindings = keys
	for name, v := range c.Theme {
		switch name {
		case "focus":
			theme.Success = lipgloss.Color(v)
			selectedRow = selectedRow.Foreground(theme.Success)
		case "accent":
			blue = blue.Foreground(lipgloss.Color(v))
		case "selection":
			selectedRow = selectedRow.Background(lipgloss.Color(v))
		}
	}
	return nil
}
