package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	noodle "lazynoodle"
)

const (
	updateAPI     = "https://api.github.com/repos/Jet-SI/lazynoodle/releases/latest"
	updateNotes   = "https://github.com/Jet-SI/lazynoodle/releases/tag/"
	updateLimit   = 1 << 20
	updateTimeout = 5 * time.Second
)

// Accept only stable vMAJOR.MINOR.PATCH tags (also allow an unprefixed version).
func stableUpdateVersion(tag string) ([3]uint64, bool) {
	var v [3]uint64
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, p := range parts {
		if len(p) > 1 && p[0] == '0' {
			return v, false
		}
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func compareUpdate(latest, current string) (int, bool) {
	a, ok := stableUpdateVersion(latest)
	b, valid := stableUpdateVersion(current)
	return slices.Compare(a[:], b[:]), ok && valid
}

func latestUpdate(transport http.RoundTripper, en bool) (string, error) {
	tr := updateLanguage(en).tr
	client := http.Client{
		Transport: transport, Timeout: updateTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequest(http.MethodGet, updateAPI, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LazyNoodle")
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New(tr("无法连接 GitHub 或请求超时", "GitHub request failed or timed out"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s (HTTP %d)", tr("GitHub 更新查询失败", "GitHub update check failed"), resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, updateLimit+1))
	if err != nil || len(body) > updateLimit {
		return "", errors.New(tr("GitHub 响应过大或读取失败", "GitHub response too large or unreadable"))
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if json.Unmarshal(body, &release) != nil || release.Draft || release.Prerelease {
		return "", errors.New(tr("GitHub 返回的稳定版信息无效", "Invalid stable release from GitHub"))
	}
	return release.Tag, nil
}

func runUpdateCheck(args []string) error {
	return updateCommand(args, os.Stdout, nil)
}

func updateCommand(args []string, out io.Writer, transport http.RoundTripper) error {
	flags := flag.NewFlagSet("check-update", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	lang := flags.String("lang", os.Getenv("LAZYNOODLE_LANG"), "")
	const usage = "lazynoodle check-update [--lang zh|en]"
	if err := flags.Parse(args); err == flag.ErrHelp {
		_, err = fmt.Fprintln(out, usage)
		return err
	} else if err != nil || flags.NArg() != 0 {
		return errors.New(usage)
	}
	en, err := language(*lang)
	if err != nil {
		return err
	}
	tr := updateLanguage(en).tr
	tag, err := latestUpdate(transport, en)
	if err != nil {
		return err
	}
	current := noodle.Version()
	order, ok := compareUpdate(tag, current)
	if !ok {
		return errors.New(tr("无法比较稳定版号", "Cannot compare stable versions"))
	}
	status := tr("已是最新版", "Up to date")
	if order > 0 {
		status = tr("有可用更新", "Update available")
	}
	if order < 0 {
		status = tr("当前版本较新", "Installed version is newer")
	}
	fmt.Fprintf(out, "%s · %s %s · %s %s\n", status, tr("当前", "Installed"), current, tr("最新稳定版", "Latest stable"), tag)
	fmt.Fprintln(out, tr("更新说明", "Release notes"), updateNotes+tag)
	if order > 0 {
		fmt.Fprintln(out, tr("通过 Homebrew 安装的用户可运行", "For Homebrew installations run"), "brew upgrade Jet-SI/tap/lazynoodle")
	}
	if err := saveUpdate(tag); err != nil {
		return errors.New(tr("无法保存更新缓存", "Could not save update cache"))
	}
	return nil
}

// Only an explicit check creates the directory. Never change permissions on
// existing directories or follow a symlink in place of the private directory.
func updateCachePath(create bool) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(base) {
		return "", os.ErrInvalid
	}
	dir := filepath.Join(base, "lazynoodle-updates")
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", os.ErrPermission
	}
	return filepath.Join(dir, "latest"), nil
}

func saveUpdate(tag string) error {
	path, err := updateCachePath(true)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".latest-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(tag)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func cachedUpdate(en bool) string {
	path, err := updateCachePath(false)
	if err != nil {
		return ""
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 64 {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 65))
	if err != nil {
		return ""
	}
	tag := string(data)
	if order, ok := compareUpdate(tag, noodle.Version()); !ok || order <= 0 {
		return ""
	}
	return updateLanguage(en).tr("有可用更新", "Update available") + " " + tag + " · lazynoodle check-update"
}

type updateLanguage bool

func (en updateLanguage) tr(zh, english string) string {
	if en {
		return english
	}
	return zh
}
