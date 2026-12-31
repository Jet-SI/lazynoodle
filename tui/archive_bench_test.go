package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkArchiveUnchanged(b *testing.B) {
	dir := b.TempDir()
	var log strings.Builder
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&log, `{"type":"stage.completed","payload":{"order_id":"job-%d","session_id":"session-%d","stage_index":0,"task_key":"execute"}}`+"\n", i, i)
	}
	if err := os.WriteFile(filepath.Join(dir, "loop-events.ndjson"), []byte(log.String()), 0600); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		p := filepath.Join(dir, "sessions", fmt.Sprintf("session-%d", i))
		if err := os.MkdirAll(p, 0700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "spawn.json"), []byte(`{"title":"example"}`), 0600); err != nil {
			b.Fatal(err)
		}
	}
	a := loadArchive(dir, archive{}, Snapshot{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a = loadArchive(dir, a, Snapshot{})
		if len(a.Records) != 100 {
			b.Fatal(len(a.Records))
		}
	}
}
