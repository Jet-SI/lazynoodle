package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Only installed on the managed scheduler's PATH. Restore the original PATH
// before calling the real CLI so nested commands cannot reenter this shim.
const reviewShim = `#!/bin/sh
set -eu
export PATH="$LN_PATH"
case "${0##*/}" in
 codex) cli="$LN_CODEX" ;;
 claude) cli="$LN_CLAUDE" ;;
 *) exit 125 ;;
esac
[ -n "$cli" ] && [ -n "$NOODLE_SESSION_ID" ] || exit 125
# Drop upstream permission overrides and the literal "default" model.
skip=0
for arg do
 shift
 if [ "$skip" = 1 ]; then skip=0; continue; fi
 case "$arg" in
  --dangerously-bypass-approvals-and-sandbox) continue ;;
  --permission-mode) skip=1; continue ;;
  --model) if [ "${1-}" = default ]; then skip=1; continue; fi ;;
 esac
 set -- "$@" "$arg"
done
# account-routing
case "$PWD" in
 "$LN_ROOT") case "$NOODLE_SESSION_ID" in
  schedule-*)
   # A manual queue needs no paid planner in the main checkout.
   # Bound the stock scheduler's idle re-poll rate.
   if [ "$LN_MANUAL" = 1 ]; then
    if grep -q '"order_id"' "$LN_ROOT/.noodle/pending-review.json" 2>/dev/null; then exec /bin/sleep 10; fi
    exec /bin/sleep 1
   fi
   exec "$cli" "$@" ;;
  *) exit 125 ;;
 esac ;;
 "$LN_ROOT"/.worktrees/*) [ "$PWD" = "$NOODLE_WORKTREE" ] || exit 125 ;;
 *) exit 125 ;;
esac
session="$NOODLE_SESSION_ID"
case "$session" in *[!a-zA-Z0-9_-]*) exit 125 ;; esac
events="$LN_ROOT/.noodle/sessions/$session/events.ndjson"
emit() {
 "$LN_ENGINE" --project-dir "$LN_ROOT" event emit stage_message --session "$session" --payload "$1" </dev/null >&2
}
hold() {
 emit '{"blocking":true,"message":"Review worktree changes before merge"}' || return 1
 grep -Fq '"blocking":true,"message":"Review worktree changes before merge"' "$events"
}
# The scheduler may trust a successful turn even if a later command fails.
# Persist a hold before starting the provider, including on retries.
if ! hold; then
 echo "Cannot register manual review. Worker not started." >&2
 exit 125
fi
"$cli" "$@"
head=$(git rev-parse HEAD)
dirty=$(git status --porcelain)
if [ -z "$dirty" ] && git -C "$LN_ROOT" merge-base --is-ancestor "$head" HEAD; then
 # Preserve explicit stage messages, including provider-requested review.
 if [ "$(grep -c '"type":"stage_message"' "$events")" = 1 ]; then
  emit '{"blocking":false,"message":"No unmerged changes"}'
 fi
else
 hold
fi
`

// Only echo a short version token. CLI output may contain unrelated diagnostics.
var noodleVersionToken = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+([-+][a-zA-Z0-9.+-]+)?$`)

func (b bootstrap) guard(cmd *exec.Cmd, data []byte) (func(), error) {
	var c dispatchConfig
	_, err := toml.Decode(string(data), &c)
	unsupported := errors.New(b.tr("无法确认人工审核。请使用 Noodle v0.1.5 本地进程和默认 CLI 路径", "Cannot enforce review. Use Noodle v0.1.5 with local process and default CLI paths"))
	if err != nil || (c.Runtime.Default != "" && c.Runtime.Default != "process") || c.Routing.Defaults.Provider == "agy" {
		return nil, unsupported
	}
	for _, agent := range c.Agents {
		if agent.Path != "" || len(agent.Args) > 0 {
			return nil, unsupported
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	version := exec.CommandContext(ctx, cmd.Path, "--version")
	version.Dir = b.root
	version.Env = cmd.Env
	out, e := version.Output()
	got := strings.TrimSpace(string(out))
	if e != nil || len(got) > 64 || !noodleVersionToken.MatchString(got) {
		return nil, errors.New(b.tr("无法确认 Noodle 版本，请检查 noodle --version 的输出。托管启动需要上游 v0.1.5", "Cannot verify Noodle version. Check noodle --version. Managed startup requires stock v0.1.5"))
	}
	if got != "v0.1.5" {
		return nil, fmt.Errorf(b.tr("检测到 Noodle %s，托管启动需要上游 v0.1.5。请用 which noodle 检查路径", "Detected Noodle %s. Managed startup requires stock v0.1.5. Check the path with which noodle"), got)
	}
	if err = b.prepareGit(); err != nil {
		return nil, err
	}
	dir, e := os.MkdirTemp("", "lazynoodle-review-")
	if e != nil {
		return nil, e
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	shim := reviewShim
	if b.routes != "" {
		router, err := os.Executable()
		if err != nil {
			cleanup()
			return nil, err
		}
		if _, err = readRoutes(b.root, b.routes); err != nil {
			cleanup()
			return nil, err
		}
		cmd.Env = append(cmd.Env, "LN_ROUTES="+b.routes, "LN_ROUTE_BIN="+router)
		// Require both values even if a scheduler filters inherited variables.
		shim = strings.Replace(shim, "# account-routing", `set -- route --config "${LN_ROUTES:?}" --exec "${0##*/}" "$@"
cli="${LN_ROUTE_BIN:?}"`, 1)
	}
	for _, name := range []string{"claude", "codex"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(shim), 0700); err != nil {
			cleanup()
			return nil, err
		}
	}
	manual := "0"
	if strings.HasPrefix(string(data), manualHeader) {
		manual = "1"
	}
	cmd.Env = append(cmd.Env, "LN_MANUAL="+manual, "PATH="+dir+":"+os.Getenv("PATH"), "LN_PATH="+os.Getenv("PATH"), "LN_ROOT="+b.root, "LN_ENGINE="+cmd.Path, "LN_CODEX="+b.tool("codex"), "LN_CLAUDE="+b.tool("claude"))
	return cleanup, nil
}
