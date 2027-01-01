package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func devView(t *testing.T, w Workspace) string {
	t.Helper()
	s := w.devScreen()
	rows := strings.Split(s, "\n")
	if len(rows) != w.height {
		t.Fatalf("height %d: %s", len(rows), s)
	}
	for _, r := range rows {
		if ansi.StringWidth(r) > w.width {
			t.Fatalf("overflow %q", r)
		}
	}
	return ansi.Strip(s)
}

func TestDevPatch(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := phoneFixture(t)
		w.width, w.height, w.focus, w.patchSeq = 28, 10, true, 3
		w.patch = `◆ Changes
diff --git a/one b/one
@@ -1 +1 @@ long long long long long title
-old
+first
@@ -12 +22 @@
-before
+第二
diff --git a/two b/two
@@ -9 +9 @@
-x
+last`
		if !strings.Contains(devView(t, w), "[]") {
			t.Fatal("missing hint")
		}
		for _, step := range [][2]string{{"]", "━━"}, {"}", "@@ -1 "}, {"}", "@@ -12 "}, {"]", "━━"}, {"}", "@@ -9 "}, {"{", "@@ -12 "}} {
			if !w.devKey(step[0]) || !strings.Contains(strings.Split(devView(t, w), "\n")[1], step[1]) {
				t.Fatal(step, devView(t, w))
			}
		}
		for _, key := range []string{"/", "第", "二", "x", "backspace", "enter", "}"} {
			if !w.devKey(key) {
				t.Fatal(key)
			}
		}
		view := devView(t, w)
		if !strings.Contains(view, "-before") || !strings.Contains(view, "22  +第二") || strings.Contains(view, "first") || strings.Contains(view, "last") {
			t.Fatal(view)
		}
		off := w.scroll
		w.devKey("/")
		w.devKey("q")
		if strings.Contains(devView(t, w), "-before") {
			t.Fatal("expected empty filter")
		}
		w.devKey("esc")
		if w.scroll != off || w.dev.query != "第二" {
			t.Fatal("cancel")
		}
		for _, key := range []string{"/", "ctrl+u", "O", "N", "E", "enter"} {
			w.devKey(key)
		}
		w.width, w.height = 100, 30
		view = devView(t, w)
		if strings.Contains(view, "+last") || !strings.Contains(view, "+first") || !strings.Contains(view, "+第二") {
			t.Fatal(view)
		}
		if !w.devKey("esc") || w.devKey("esc") {
			t.Fatal("escape layers")
		}
		w.devKey("/")
		w.devKey("x")
		w.patchSeq++
		if !strings.Contains(devView(t, w), "+last") || w.devKey("q") {
			t.Fatal("stale filter")
		}
	}
}

func TestDevToolLog(t *testing.T) {
	w := phoneFixture(t)
	w.width, w.height, w.logs, w.focus, w.follow = 28, 10, true, true, true
	id := w.logID()
	if id == "" {
		t.Fatal("missing session")
	}
	w.snapshot.EventsBySession = map[string][]EventLine{id: {
		{Label: "Prompt", Body: "bash secret"},
		{Label: "Bash", Category: traceFilterThink, Body: "hidden"},
		{Label: "custom", Category: traceFilterTools, Body: "structured"},
		{Label: "exec_command", Body: "local"},
	}}
	if !strings.Contains(devView(t, w), "t ") || !w.devKey("t") {
		t.Fatal("toggle")
	}
	view := devView(t, w)
	if strings.Contains(view, "hidden") || strings.Contains(view, "secret") || !strings.Contains(view, "structured") || !strings.Contains(view, "local") {
		t.Fatal(view)
	}
	w.devKey("f")
	w.snapshot.EventsBySession[id] = []EventLine{{Label: "Bash", Body: "newest"}}
	if view = devView(t, w); strings.Contains(view, "newest") || !strings.Contains(view, "local") {
		t.Fatal(view)
	}
	if !w.devKey("t") || !strings.Contains(devView(t, w), "hidden") || len(w.pausedLog) != 4 {
		t.Fatal("original events lost")
	}
	w.follow = true
	w.devKey("t")
	if !strings.Contains(devView(t, w), "newest") {
		t.Fatal("not following")
	}
	w.snapshot.EventsBySession[id] = nil
	if view = devView(t, w); !strings.Contains(view, tr("暂无工具调用", "No tool calls yet")) {
		t.Fatal(view)
	}
}

func TestDevUsageWeek(t *testing.T) {
	defer SetEnglish(english)
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.Local)
	var w Workspace
	w.width, w.height = 28, 10
	w.now = func() time.Time { return now }
	r := record{ID: "one", Started: now, Seconds: 75, ReportedTokens: 123}
	w.snapshot.History = archive{Records: []record{r, {ID: "two", Started: now}, {ID: "old", Started: now.AddDate(0, 0, -7), ReportedUSD: 77}, {ID: "later", Started: now.AddDate(0, 0, 1), Seconds: 88}, {ID: "undated", ReportedTokens: 555}}, Index: map[string]record{"one": r, "first": {Started: now.AddDate(0, 0, -6)}}}
	w.snapshot.Active = []Session{{ID: "one", TotalCostUSD: 1.23}}
	w.snapshot.EventsBySession = map[string][]EventLine{"first": {{Label: "usage", Body: "tokens=345"}}}
	w.snapshot.TotalCostUSD = 999
	days := usageWeek(w.snapshot, now)
	if d := days[6]; d.sessions != 2 || d.tokens != 123 || d.usd != 1.23 || d.seconds != 75 || d.tokensKnown != 1 || days[0].tokens != 345 {
		t.Fatal(days)
	}
	if w.devScreen() != "" || w.devKey("t") {
		t.Fatal("closed")
	}
	w.searching = true
	if w.devKey("f10") {
		t.Fatal("stole search input")
	}
	w.searching = false
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		if !w.devKey("f10") || !w.devKey("n") {
			t.Fatal("trend keys")
		}
		view := devView(t, w)
		for _, want := range []string{"12-26", "01-01", "123*", "1.23*", "1m15s*", "345", "Tokens"} {
			if !strings.Contains(view, want) {
				t.Fatal(want, view)
			}
		}
		if strings.Contains(view, "999") || strings.Contains(view, "0.00") || strings.Contains(view, "555") {
			t.Fatal(view)
		}
		if !w.devKey("esc") || w.devScreen() != "" {
			t.Fatal("close")
		}
	}
}
