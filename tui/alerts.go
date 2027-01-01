package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"
)

func (w Workspace) alertCount() string {
	n := len(w.incidents())
	if n == 0 {
		return ""
	}
	return warnStyle.Render(fmt.Sprintf(" F8 !%d", n))
}

type alertKey struct{ id, session string }

// The first snapshot may include old failures. Surface them on the board,
// but only send desktop notifications for changes observed while attached.
func (w *Workspace) newAlerts() int {
	current := map[alertKey]bool{}
	fresh := 0
	for _, r := range w.incidents() {
		key := alertKey{r.id, r.session}
		if w.notified != nil && !w.notified[key] && !current[key] {
			fresh++
		}
		current[key] = true
	}
	w.notified = current
	return fresh
}

type notificationError struct{}

func (w *Workspace) notifyAlerts() tea.Cmd {
	if runtime.GOOS != "darwin" || w.client == nil || os.Getenv("LAZYNOODLE_NOTIFY") != "1" {
		return nil
	}
	n := w.newAlerts()
	if n == 0 {
		return nil
	}
	body := fmt.Sprintf(tr("新增 %d 条异常提醒，按 F8 查看", "%d new alerts. Press F8 for details."), n)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if exec.CommandContext(ctx, "/usr/bin/osascript", "-e", `on run argv
display notification (item 1 of argv) with title "LazyNoodle"
end run`, body).Run() != nil {
			return notificationError{}
		}
		return nil
	}
}
