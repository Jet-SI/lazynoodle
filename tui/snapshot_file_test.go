package tui

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func snapshotFileFixture(t *testing.T, data []byte) (string, os.FileInfo) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "private-name")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(1700000000, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, info
}

func TestSnapshotFileRead(t *testing.T) {
	for name, want := range map[string][]byte{
		"normal": []byte(`{"version":1}`),
		"empty":  nil,
		"limit":  bytes.Repeat([]byte("a"), 8<<20),
	} {
		t.Run(name, func(t *testing.T) {
			path, info := snapshotFileFixture(t, want)
			got, stamp, err := LoadSnapshotFile(path)
			if err != nil || !bytes.Equal(got, want) || !stamp.Equal(info.ModTime()) {
				t.Fatalf("got %d bytes, stamp %v, error %v", len(got), stamp, err)
			}
		})
	}
}

func checkSnapshotFileRejected(t *testing.T, data []byte, stamp time.Time, err error) {
	t.Helper()
	if err == nil || data != nil || !stamp.IsZero() {
		t.Fatalf("expected failure without data or timestamp, got %d bytes, %v, %v", len(data), stamp, err)
	}
	if strings.Contains(err.Error(), "private-name") || strings.Contains(err.Error(), "private-content") || strings.Contains(err.Error(), "/") {
		t.Fatalf("unsafe error: %v", err)
	}
}

func TestSnapshotFileInvalid(t *testing.T) {
	path, _ := snapshotFileFixture(t, []byte("private-content"))
	link := path + ".link"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	large, _ := snapshotFileFixture(t, make([]byte, (8<<20)+1))
	for _, p := range []string{path + ".missing", filepath.Dir(path), link, large} {
		data, stamp, err := LoadSnapshotFile(p)
		checkSnapshotFileRejected(t, data, stamp, err)
	}
}

func TestSnapshotFileFIFO(t *testing.T) {
	path, info := snapshotFileFixture(t, nil)
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	for _, load := range []func(string) ([]byte, time.Time, error){
		LoadSnapshotFile,
		// Simulate replacement between Lstat and OpenFile.
		func(p string) ([]byte, time.Time, error) { return openSnapshotFile(p, info) },
	} {
		var data []byte
		var stamp time.Time
		var err error
		done := make(chan struct{})
		go func() {
			data, stamp, err = load(path)
			close(done)
		}()
		select {
		case <-done:
			checkSnapshotFileRejected(t, data, stamp, err)
		case <-time.After(2 * time.Second):
			t.Fatal("blocked opening FIFO")
		}
	}
}

func TestSnapshotFileReplacedBeforeOpen(t *testing.T) {
	path, info := snapshotFileFixture(t, []byte("old"))
	replacement, _ := snapshotFileFixture(t, []byte("new"))
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	data, stamp, err := openSnapshotFile(path, info)
	checkSnapshotFileRejected(t, data, stamp, err)
}

type changingSnapshotFile struct {
	*os.File
	read func([]byte) (int, error)
}

func (f changingSnapshotFile) Read(p []byte) (int, error) { return f.read(p) }

func TestSnapshotFileDuringRead(t *testing.T) {
	for _, mode := range []string{"replace", "mtime", "grow", "error"} {
		t.Run(mode, func(t *testing.T) {
			path, info := snapshotFileFixture(t, []byte("old"))
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			total := 0
			reader := changingSnapshotFile{f, func(p []byte) (int, error) {
				if total > 0 {
					n, err := f.Read(p)
					total += n
					return n, err
				}
				n, err := f.Read(p[:1])
				if err != nil {
					t.Fatal(err)
				}
				total += n
				switch mode {
				case "replace":
					replacement, _ := snapshotFileFixture(t, []byte("new"))
					err = os.Rename(replacement, path)
				case "mtime":
					stamp := info.ModTime().Add(time.Hour)
					err = os.Chtimes(path, stamp, stamp)
				case "grow":
					err = os.Truncate(path, 10<<20)
				case "error":
					return n, errors.New(path + " private-content")
				}
				if err != nil {
					t.Fatal(err)
				}
				return n, nil
			}}
			data, stamp, err := readOpenedSnapshot(path, info, reader)
			checkSnapshotFileRejected(t, data, stamp, err)
			if total > (8<<20)+1 {
				t.Fatalf("read %d bytes", total)
			}
		})
	}
}
