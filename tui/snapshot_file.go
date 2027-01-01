package tui

import (
	"errors"
	"io"
	"os"
	"syscall"
	"time"
)

const snapshotFileLimit = 8 << 20

// LoadSnapshotFile reads a bounded regular file and returns its modification time.
func LoadSnapshotFile(path string) ([]byte, time.Time, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > snapshotFileLimit {
		return nil, time.Time{}, errors.New(tr("需要可读且不超过 8 MiB 的普通文件", "Expected a readable regular file up to 8 MiB"))
	}
	return openSnapshotFile(path, info)
}

func openSnapshotFile(path string, info os.FileInfo) ([]byte, time.Time, error) {
	// A FIFO or symlink may have replaced the file since Lstat.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, time.Time{}, errors.New(tr("无法打开快照文件", "Cannot open snapshot file"))
	}
	defer f.Close()
	return readOpenedSnapshot(path, info, f)
}

type snapshotFileReader interface {
	io.Reader
	Stat() (os.FileInfo, error)
}

func readOpenedSnapshot(path string, info os.FileInfo, f snapshotFileReader) ([]byte, time.Time, error) {
	changed := errors.New(tr("快照文件已变化", "Snapshot file changed"))
	before, err := f.Stat()
	if err != nil || !sameSnapshotFile(info, before) {
		return nil, time.Time{}, changed
	}
	// Probe one byte past the validated size to catch growth even if it is undone.
	data, err := io.ReadAll(io.LimitReader(f, before.Size()+1))
	if err != nil {
		return nil, time.Time{}, errors.New(tr("无法读取快照文件", "Cannot read snapshot file"))
	}
	after, err := f.Stat()
	if err != nil || !sameSnapshotFile(before, after) || int64(len(data)) != before.Size() {
		return nil, time.Time{}, changed
	}
	// An atomic rename leaves the open descriptor pointing at the old file.
	current, err := os.Lstat(path)
	if err != nil || !sameSnapshotFile(after, current) {
		return nil, time.Time{}, changed
	}
	return data, after.ModTime(), nil
}

func sameSnapshotFile(a, b os.FileInfo) bool {
	return b.Mode().IsRegular() && os.SameFile(a, b) && a.Mode() == b.Mode() &&
		a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
