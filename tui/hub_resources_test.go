package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHubResources(t *testing.T) {
	old := english
	defer SetEnglish(old)
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	accounts := write("quota.json", `{"version":1,"accounts":[{"name":"demo","agent":"Codex","state":"in","plan":"Plus","limits":[{"title":"5h","used":96.5,"resets":null}]},{"name":"guest","agent":"Claude","state":"out","plan":null,"limits":[]}]}`)
	usage := write("usage.json", `{"version":1,"days":7,"accounts":[{"name":"custom","source":"worker","incomplete":true,"days":[{"day":"2026-12-30","tokens":1}]},{"name":"demo","partial":false,"days":[{"day":"2026-12-31","tokens":120},{"day":"2027-01-01","tokens":345}]},{"name":"unknown","days":[]}]}`)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		h := &ProjectHub{width: 28, height: 10}
		if err := h.ImportResources(accounts, usage); err != nil {
			t.Fatal(err)
		}
		press := func(r rune) { h.Update(tea.KeyPressMsg{Code: r}) }
		check := func(want string) {
			view := ansi.Strip(h.View().Content)
			if !strings.Contains(view, want) || len(strings.Split(view, "\n")) > 10 {
				t.Fatalf("%s: %s", want, view)
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) > 28 {
					t.Fatal(line)
				}
			}
		}
		check("3.5%")
		check("345")
		press(tea.KeyRight)
		check("guest")
		press('l')
		check(tr("部分数据", "Partial"))
		press('l')
		check(tr("暂无用量", "No usage"))
		press(tea.KeyEnter)
		if h.Projects() != nil {
			t.Fatal("unexpected attachment")
		}
		press(tea.KeyTab)
		if h.tab != 0 {
			t.Fatal(h.tab)
		}
		press('5')
		check("unknown")
	}
}

func TestResourceFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "usage.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"days":1,"accounts":[{"name":"test","partial":true,"days":[]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	h := &ProjectHub{width: 32, height: 10}
	if err := h.ImportResources("", path); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.View().Content, "test") {
		t.Fatal(h.View().Content)
	}
	if err := h.ImportResources(path, ""); err == nil {
		t.Fatal("usage file accepted as quota")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadSnapshotFile(link); err == nil {
		t.Fatal("accepted symlink")
	}
	if err := os.Truncate(path, 8<<20+1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadSnapshotFile(path); err == nil {
		t.Fatal("accepted oversized file")
	}
}
