package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	noodle "lazynoodle"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (fn updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func isolateUpdates(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LAZYNOODLE_LANG", "zh")
}

func TestCompareUpdate(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"v1.10.0", "1.9.9", 1}, {"v2.0.0", "v1.99.99", 1}, {"1.2.3", "v1.2.3", 0}, {"1.2.3", "1.2.4", -1},
	} {
		if got, ok := compareUpdate(tc.a, tc.b); !ok || got != tc.want {
			t.Errorf("%+v got %d %v", tc, got, ok)
		}
	}
	for _, bad := range []string{"", "v1.2", "v01.2.3", "v1.2.3-beta", "1.2.3+meta", "1.2.3.4", "18446744073709551616.0.0", "1.2.3\n", "v1.2.3\x1b", "-1.2.3"} {
		if _, ok := compareUpdate(bad, "v1.0.0"); ok {
			t.Errorf("accepted %q", bad)
		}
		if _, ok := compareUpdate("v1.0.0", bad); ok {
			t.Errorf("accepted local %q", bad)
		}
	}
}

func TestUpdateCommandAndCache(t *testing.T) {
	isolateUpdates(t)
	if cachedUpdate(true) != "" {
		t.Fatal("unexpected initial notice")
	}
	if _, err := updateCachePath(false); err == nil {
		t.Fatal("read created cache directory")
	}
	tag := "v999.10.0"
	calls := 0
	transport := updateTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		deadline, ok := r.Context().Deadline()
		if !ok || time.Until(deadline) > 5*time.Second || r.Method != "GET" || r.URL.String() != "https://api.github.com/repos/Jet-SI/lazynoodle/releases/latest" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"` + tag + `","html_url":"untrusted","body":"untrusted"}`))}, nil
	})
	var out strings.Builder
	for _, tc := range []struct {
		args []string
		en   bool
		want string
	}{
		{nil, false, "有可用更新"}, {[]string{"--lang", "en"}, true, "Update available"},
	} {
		out.Reset()
		if err := updateCommand(tc.args, &out, transport); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), tc.want) || !strings.Contains(out.String(), updateNotes+tag) || strings.Contains(out.String(), "untrusted") {
			t.Fatal(out.String())
		}
		if s := cachedUpdate(tc.en); !strings.Contains(s, tc.want) || !strings.Contains(s, tag) || strings.ContainsAny(s, "\r\n") {
			t.Fatal(s)
		}
	}
	path, err := updateCachePath(false)
	if err != nil {
		t.Fatal(err)
	}
	for p, mode := range map[string]os.FileMode{path: 0600, filepath.Dir(path): 0700} {
		if info, err := os.Stat(p); err != nil || info.Mode().Perm() != mode {
			t.Fatalf("wrong permissions %s", p)
		}
	}
	for _, args := range [][]string{{"--lang", "xx"}, {"--lang"}, {"extra"}, {"--install"}} {
		if updateCommand(args, &out, transport) == nil {
			t.Fatal(args)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	for _, tag = range []string{noodle.Version(), "v0.0.0"} {
		if err := updateCommand(nil, &out, transport); err != nil || cachedUpdate(false) != "" {
			t.Fatal(tag, err)
		}
	}
	for _, bad := range []string{"v999.0.0\nunsafe", strings.Repeat("9", 80)} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil || cachedUpdate(true) != "" {
			t.Fatal(bad, err)
		}
	}
}

func TestUpdateFailuresPreserveCache(t *testing.T) {
	isolateUpdates(t)
	if err := saveUpdate("v999.0.0"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		code int
		body string
	}{
		{302, ""}, {403, ""}, {200, "{"}, {200, `{"tag_name":"v2.0.0","draft":true}`}, {200, `{"tag_name":"v2.0.0","prerelease":true}`},
		{200, `{"tag_name":"v2.0.0-rc1"}`}, {200, `{"tag_name":"v2.0.0\nunsafe"}`}, {200, `{"tag_name":"v2.0.0"}` + strings.Repeat(" ", updateLimit)},
	} {
		calls := 0
		err := updateCommand(nil, io.Discard, updateTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: tc.code, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}))
		if err == nil || calls != 1 || !strings.Contains(cachedUpdate(true), "v999.0.0") {
			t.Fatalf("status %d calls %d err %v", tc.code, calls, err)
		}
	}
}
