package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
	"lazynoodle/tui"
)

func configureRoutes(h *tui.ProjectHub, opt *projectOptions) error {
	root, err := filepath.Abs(opt.dir)
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	path := opt.routes
	parent := filepath.Dir(path)
	if filepath.Clean(path) != path || !trustedRoutePath(root, parent, true) {
		return errors.New("use a private config directory outside the project / 请使用项目外的私有配置目录")
	}
	var base []byte
	var cfg accountRoutes
	_, err = os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if !trustedRoutePath(root, opt.accounts, false) {
			return errors.New("new routes require a trusted absolute --accounts file / 新建配置需要可信的 --accounts 绝对路径")
		}
		cfg.Snapshot = opt.accounts
	} else {
		if err != nil || !trustedRoutePath(root, path, false) {
			return errors.New("untrusted routes file / 路由文件不可信")
		}
		base, _, err = tui.LoadSnapshotFile(path)
		if err != nil {
			return err
		}
		cfg, err = decodeRoutes(root, base)
		if err != nil {
			return err
		}
		if opt.accounts != "" && opt.accounts != cfg.Snapshot {
			return errors.New("snapshot mismatch / 快照路径与路由配置不一致")
		}
		opt.accounts = cfg.Snapshot
	}
	h.ConfigureRoutes(path, tui.RouteDraft(cfg), func(d tui.RouteDraft, save bool) ([]string, error) {
		var buf bytes.Buffer
		if err := toml.NewEncoder(&buf).Encode(d); err != nil {
			return nil, err
		}
		checked, err := decodeRoutes(root, buf.Bytes())
		if err != nil {
			return nil, err
		}
		all, now, err := checked.quotaSnapshot()
		if err != nil {
			return nil, err
		}
		var lines []string
		for _, provider := range []string{"codex", "claude"} {
			if !slices.ContainsFunc(checked.Profiles, func(p accountProfile) bool { return p.Provider == provider }) {
				continue
			}
			profile, left, e := checked.pickProfile(provider, "", all, now)
			if e != nil {
				return nil, fmt.Errorf("%s unavailable / %s 暂无可用账号", provider, provider)
			}
			lines = append(lines, fmt.Sprintf("%s → %s  %.2f%%", provider, profile.Name, left))
		}
		if save {
			if err := saveRoutes(root, path, base, buf.Bytes()); err != nil {
				return nil, err
			}
			base = bytes.Clone(buf.Bytes())
		}
		return lines, nil
	})
	return nil
}

// Publish a complete private file. A new configuration never replaces a file.
func saveRoutes(root, path string, base, data []byte) error {
	dir := filepath.Dir(path)
	conflict := errors.New("file changed, reopen / 文件已变更，请重新打开")
	if !trustedRoutePath(root, dir, true) {
		return conflict
	}
	f, err := os.CreateTemp(dir, ".routes-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if base == nil {
		return os.Link(f.Name(), path)
	}
	if !trustedRoutePath(root, path, false) {
		return conflict
	}
	current, _, err := tui.LoadSnapshotFile(path)
	if err != nil || !bytes.Equal(base, current) {
		return conflict
	}
	return os.Rename(f.Name(), path)
}
