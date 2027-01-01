package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode"

	"lazynoodle/tui"
)

var githubRef = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9][a-zA-Z0-9-]*)/([a-zA-Z0-9_.-]+)/(issues|pull)/([1-9][0-9]*)$`)

// Read only a title and state. Never import bodies, comments or patches as instructions.
func githubDraft(url string, en bool) (string, error) {
	m := githubRef.FindStringSubmatch(url)
	if m == nil || m[2] == "." || m[2] == ".." {
		return "", errors.New("expected https://github.com/OWNER/REPO/issues/123 or /pull/123")
	}
	kind := "issue"
	if m[3] == "pull" {
		kind = "pr"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", kind, "view", m[4], "--repo", "github.com/"+m[1]+"/"+m[2], "--json", "title,state")
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	var item struct{ Title, State string }
	data, err := cmd.Output()
	if err != nil || json.Unmarshal(data, &item) != nil || item.Title == "" {
		return "", errors.New("cannot read GitHub metadata via gh / 请检查 gh 登录、仓库权限和链接")
	}
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
				return ' '
			}
			return r
		}, s)
	}
	title := []rune(clean(item.Title))
	if len(title) > 220 {
		title = append(title[:220], '…')
	}
	action := "Investigate this issue. Report findings without modifying files."
	if kind == "pr" {
		action = "Review this pull request. Report findings without modifying files."
	}
	if !en {
		action = "只读分析这个 Issue，报告结论，不修改文件。"
		if kind == "pr" {
			action = "只读审查这个 PR，报告结论，不修改文件。"
		}
	}
	return fmt.Sprintf("%s\n%s\nGitHub metadata (%s) %q", action, url, clean(item.State), string(title)), nil
}

func openGitHubDraft(w *tui.Workspace, url string, en bool) error {
	text, err := githubDraft(url, en)
	if err == nil {
		w.OpenDraft(text)
	}
	return err
}
