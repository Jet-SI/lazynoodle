package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

func coverage(p providerUsage) string {
	return fmt.Sprintf(tr("上报覆盖 · 费用 %d/%d · Token %d/%d", "Coverage · Cost %d/%d · Tokens %d/%d"), p.reportedCost, p.sessions, p.reportedTokens, p.sessions)
}

// A brand new provider is not a failing one. Only compare established samples.
func betterRecord(history archive, a, b string) bool {
	x, y := agentHealth(history, a), agentHealth(history, b)
	return x.known() >= 5 && y.known() >= 5 && x.Score > y.Score
}

func healthLines(h archive) []string {
	var lines []string
	for _, agent := range []string{"codex", "claude", "agy"} {
		stats := agentHealth(h, agent)
		rate := "—"
		if stats.Score >= 0 {
			rate = fmt.Sprintf("%d%%", stats.Score)
		}
		median := "—"
		if stats.MedianSeconds > 0 {
			median = durationLabel(stats.MedianSeconds)
		}
		line := fmt.Sprintf(tr("%s  %s · 成功 %d 失败 %d 受阻 %d 未知 %d · 中位 %s", "%s  %s · %d OK %d failed %d blocked %d unknown · median %s"), agent, rate, stats.Success, stats.Failed, stats.Blocked, stats.Unknown, median)
		if stats.Stalled > 0 {
			line += fmt.Sprintf(tr(" · 卡住 %d", " · stuck %d"), stats.Stalled)
		}
		if recentWriteDenial(h, agent) {
			line += tr(" · 近期写入被拒", " · recent write denial")
		}
		lines = append(lines, line)
	}
	return lines
}

// DoctorStatus uses the same PID, lock and loopback ownership checks as the TUI.
// Never start a scheduler, contact a provider or print session messages.
func DoctorStatus(root string) ([]string, bool) {
	ready := true
	var cfg struct{ Server struct{ Port int } }
	config := filepath.Join(root, ".noodle.toml")
	if fi, err := os.Stat(config); err != nil || !fi.Mode().IsRegular() {
		return nil, false
	}
	if _, err := toml.DecodeFile(config, &cfg); err != nil {
		return []string{tr("调度器配置不可用", "Scheduler configuration unavailable")}, false
	}
	dir := filepath.Join(root, ".noodle")
	var s Snapshot
	var out []string
	c, err := localClient(dir, cfg.Server.Port)
	if err == nil {
		s, err = c.snapshotOnly()
	}
	if err != nil {
		out = append(out, tr("[警告] 调度器未连接 · 核对端口，确认未运行后可用 lazynoodle up", "[WARN] Scheduler unavailable · check port and process before lazynoodle up"))
	} else {
		out = append(out, fmt.Sprintf(tr("调度器在线 · %s · 运行 %d 待审 %d", "Scheduler online · %s · running %d pending %d"), one(s.Mode), len(s.Active), len(s.PendingReviews)))
	}
	if err == nil {
		if s.Mode != "supervised" {
			ready = false
			out = append(out, tr("[错误] 非监督模式，无法派发", "[ERROR] Dispatch requires supervised mode"))
		}
		if reason := dispatchFailure(dir, time.Now()); reason != "" {
			ready = false
			out = append(out, reason)
		}
	}
	s.History = loadArchive(dir, archive{}, s)
	out = append(out, tr("执行者健康 · 每位最近 20 次", "Agent health · last 20 each"))
	out = append(out, healthLines(s.History)...)
	summary := aggregateUsage(s)
	out = append(out, coverage(summary.total))
	for _, p := range summary.providers {
		out = append(out, fmt.Sprintf("%s · %s · %s tokens · %s", one(p.provider), formatUsageCost(p.costUSD, p.reportedCost > 0), formatUsageTokens(p.tokens, p.reportedTokens > 0), coverage(p)))
	}
	conflicts := 0
	for _, r := range s.History.Records {
		e, ok := s.History.events.terminal[r.Order]
		if !ok || e.session != r.ID || e.rejected {
			continue
		}
		if (e.failed && r.State == "completed") || (!e.failed && r.State == "failed") {
			conflicts++
		}
	}
	if conflicts > 0 {
		out = append(out, fmt.Sprintf(tr("[警告] %d 次会话与调度器结论不一致，请核对历史", "[WARN] %d session outcomes disagree with scheduler. Inspect history."), conflicts))
	}
	for _, a := range s.Active {
		if reason := stallReason(a, s.UpdatedAt); reason != "" {
			out = append(out, strings.Join([]string{one(a.Provider), reason}, " · "))
		}
	}
	return out, ready
}

// Read only a bounded tail. A past failure must not poison a recovered project.
func logTail(p string) []byte {
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	size := min(fi.Size(), 65536)
	data := make([]byte, size)
	n, _ := f.ReadAt(data, fi.Size()-size)
	return data[:n]
}

func dispatchFailure(dir string, now time.Time) string {
	lines := bytes.Split(logTail(filepath.Join(dir, "loop-events.ndjson")), []byte{'\n'})
	scheduled := false
	for i := len(lines) - 1; i >= 0; i-- {
		var e struct {
			Type    string
			At      time.Time
			Payload struct {
				Session string `json:"session_id"`
			}
		}
		if json.Unmarshal(lines[i], &e) != nil || e.At.After(now) {
			continue
		}
		switch e.Type {
		case "order.completed":
			return ""
		case "bootstrap.completed", "schedule.completed":
			scheduled = true
		case "bootstrap.exhausted":
			if !scheduled && now.Sub(e.At) < time.Minute {
				return tr("[错误] 调度初始化失败，检查 schedule 技能和执行者", "[ERROR] Bootstrap exhausted. Check schedule skill and provider")
			}
		case "stage.failed":
			id := e.Payload.Session
			if now.Sub(e.At) < time.Minute && filepath.IsLocal(id) && filepath.Base(id) == id && bytes.Contains(logTail(filepath.Join(dir, "sessions", id, "stderr.log")), []byte("Cannot register manual review. Worker not started.")) {
				return tr("[错误] 未能登记人工审核，已阻止执行。请检查事件日志和目录权限", "[ERROR] Review registration failed. Worker blocked. Check event log and directory permissions")
			}
		}
	}
	return ""
}
