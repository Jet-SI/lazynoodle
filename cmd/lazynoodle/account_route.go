package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
	"lazynoodle/internal/ofstats"
	"lazynoodle/tui"
)

type accountProfile = tui.RouteProfile
type accountRoutes tui.RouteDraft

var profileName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,95}$`)

func profileVariable(provider string) string {
	switch provider {
	case "codex":
		return "CODEX_HOME"
	case "claude":
		return "CLAUDE_CONFIG_DIR"
	}
	return ""
}

// Only explicitly supplied, user-owned files and directories outside the
// project can bind a snapshot label to a CLI profile. Never inspect secrets.
func trustedRoutePath(root, path string, dir bool) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || (dir && !info.IsDir()) || (!dir && !info.Mode().IsRegular()) || info.Mode().Perm()&0022 != 0 {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, resolved)
	return err == nil && !filepath.IsLocal(rel)
}

func readRoutes(root, path string) (accountRoutes, error) {
	var cfg accountRoutes
	bad := errors.New("invalid or untrusted routing config / 路由配置或路径不可信")
	if !trustedRoutePath(root, path, false) {
		return cfg, bad
	}
	data, _, err := tui.LoadSnapshotFile(path)
	if err != nil {
		return cfg, bad
	}
	return decodeRoutes(root, data)
}

func decodeRoutes(root string, data []byte) (accountRoutes, error) {
	var cfg accountRoutes
	bad := errors.New("invalid routing config / 请检查名称、目录权限和重复映射")
	meta, err := toml.Decode(string(data), &cfg)
	if err != nil || len(meta.Undecoded()) != 0 || len(cfg.Profiles) == 0 || !trustedRoutePath(root, cfg.Snapshot, false) {
		return cfg, bad
	}
	seen := map[string]string{}
	homes := map[string]bool{}
	for _, p := range cfg.Profiles {
		if !profileName.MatchString(p.Name) || profileVariable(p.Provider) == "" || seen[p.Name] != "" || !trustedRoutePath(root, p.Home, true) {
			return cfg, bad
		}
		home, err := filepath.EvalSymlinks(p.Home)
		if err != nil || homes[home] {
			return cfg, bad
		}
		seen[p.Name] = p.Provider
		homes[home] = true
	}
	for provider, name := range cfg.Pin {
		if profileVariable(provider) == "" || seen[name] != provider {
			return cfg, bad
		}
	}
	return cfg, nil
}

func (c accountRoutes) selectProfile(provider, pin string) (accountProfile, float64, error) {
	all, now, err := c.quotaSnapshot()
	if err != nil {
		return accountProfile{}, 0, err
	}
	return c.pickProfile(provider, pin, all, now)
}

func (c accountRoutes) quotaSnapshot() ([]ofstats.Account, time.Time, error) {
	data, stamp, err := tui.LoadSnapshotFile(c.Snapshot)
	now := time.Now()
	if err != nil || stamp.After(now) || now.Sub(stamp) > 15*time.Minute {
		return nil, now, errors.New("need a current accounts snapshot (15 min) / 请更新额度快照（15 分钟）")
	}
	all, err := ofstats.ParseQuota(data)
	return all, now, err
}

func (c accountRoutes) pickProfile(provider, pin string, all []ofstats.Account, now time.Time) (accountProfile, float64, error) {
	var zero accountProfile
	allowed := []string{}
	for _, p := range c.Profiles {
		if p.Provider == provider {
			allowed = append(allowed, p.Name)
		}
	}
	if pin == "" {
		pin = c.Pin[provider]
	}
	name, left, err := ofstats.SelectAccount(all, provider, pin, allowed, now)
	if err != nil {
		return zero, 0, err
	}
	for _, p := range c.Profiles {
		if p.Name == name && p.Provider == provider {
			return p, left, nil
		}
	}
	return zero, 0, errors.New("unmapped account / 账号未配置")
}

func profileEnv(env []string, p accountProfile) []string {
	out := make([]string, 0, len(env)+1)
	for _, v := range env {
		key, _, _ := strings.Cut(v, "=")
		switch key {
		case "CODEX_HOME", "CLAUDE_CONFIG_DIR", "OPENAI_API_KEY", "OPENAI_BASE_URL",
			"CODEX_API_KEY", "CODEX_ACCESS_TOKEN", "CODEX_AUTH_JSON",
			"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL",
			"CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR",
			"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
			"LN_ROUTE_BIN", "LN_ROUTES":
			continue
		}
		out = append(out, v)
	}
	return append(out, profileVariable(p.Provider)+"="+p.Home)
}

func runAccountRoute(args []string, out io.Writer) error {
	f := flag.NewFlagSet("lazynoodle route", flag.ContinueOnError)
	const usage = "usage: lazynoodle route --config FILE [--account NAME] [--exec [--jet-worker]] codex|claude [CLI_ARGS...]"
	f.Usage = func() { fmt.Fprintln(f.Output(), usage); f.PrintDefaults() }
	path := f.String("config", "", "Absolute path to trusted routes.toml / 路由配置绝对路径")
	pin := f.String("account", "", "Pin one profile / 指定账号")
	run := f.Bool("exec", false, "Run CLI instead of preview / 实际执行")
	jet := f.Bool("jet-worker", false, "Use the Jet worker launcher after its worktree checks / 使用已检查工作树的 Jet 启动器")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	provider := f.Arg(0)
	invalid := false
	f.Visit(func(o *flag.Flag) {
		if o.Name == "account" && *pin == "" {
			invalid = true
		}
	})
	if invalid || (*jet && !*run) || profileVariable(provider) == "" || *path == "" || (!*run && f.NArg() != 1) {
		return errors.New(usage)
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	// A managed worker runs inside .worktrees. Keep the parent checkout
	// outside the trust boundary as well as the worker's own directory.
	if *jet {
		parent := os.Getenv("JET_ROOT")
		physical, resolveErr := filepath.EvalSymlinks(root)
		agent := os.Getenv("NOODLE_PROVIDER")
		if resolveErr != nil || physical != root || !filepath.IsAbs(parent) || filepath.Clean(parent) != parent ||
			os.Getenv("NOODLE_SESSION_ID") == "" || os.Getenv("NOODLE_WORKTREE") != root ||
			filepath.Dir(root) != filepath.Join(parent, ".worktrees") || (agent != "" && agent != provider) {
			return errors.New("invalid Jet worker context / Jet 任务上下文无效")
		}
		root = parent
	} else if os.Getenv("LN_ROUTE_BIN") != "" && os.Getenv("LN_ROUTES") == *path {
		if parent := os.Getenv("LN_ROOT"); filepath.IsAbs(parent) {
			if rel, e := filepath.Rel(parent, root); e == nil && filepath.IsLocal(rel) {
				root = parent
			}
		}
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	cfg, err := readRoutes(root, *path)
	if err != nil {
		return err
	}
	p, left, err := cfg.selectProfile(provider, *pin)
	if err != nil {
		return err
	}
	if !*run {
		_, err = fmt.Fprintf(out, "%s → %s  %.2f%% left / 剩余\n", provider, p.Name, left)
		return err
	}
	// Jet puts its guards first on PATH. Keep them for child Git commands
	// but launch the provider captured before the guards were installed.
	tool := provider
	if *jet {
		tool = os.Getenv("JET_" + strings.ToUpper(provider))
		if !filepath.IsAbs(tool) || filepath.Base(tool) != provider {
			return errors.New("invalid Jet provider path / Jet 执行者路径无效")
		}
	}
	cli := (bootstrap{root: root}).tool(tool)
	if cli == "" {
		return errors.New("trusted provider CLI unavailable / 找不到可信的执行者")
	}
	return syscall.Exec(cli, append([]string{cli}, f.Args()[1:]...), profileEnv(os.Environ(), p))
}
