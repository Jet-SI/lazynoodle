package main

import (
	"errors"
	"testing"
)

func TestLanguage(t *testing.T) {
	tests := []struct {
		name        string
		arg         string
		lcAll       string
		lcMessages  string
		lang        string
		wantEnglish bool
		wantErr     bool
	}{
		{name: "explicit en overrides Chinese", arg: "en", lcAll: "zh_CN.UTF-8", wantEnglish: true},
		{name: "explicit EN-US overrides Chinese", arg: "EN-US", lang: "zh_TW.UTF-8", wantEnglish: true},
		{name: "explicit zh overrides English", arg: "zh", lcAll: "en_US.UTF-8"},
		{name: "explicit zh-CN overrides English", arg: "zh-CN", lcMessages: "en_US.UTF-8"},
		{name: "explicit zh-Hans overrides English", arg: "zh-Hans", lang: "en_US.UTF-8"},
		{name: "LC_ALL wins over both", arg: "auto", lcAll: "C", lcMessages: "zh_CN.UTF-8", lang: "zh_TW.UTF-8", wantEnglish: true},
		{name: "Chinese LC_ALL wins", arg: "auto", lcAll: "zh_CN.UTF-8", lcMessages: "en_US.UTF-8", lang: "en_US.UTF-8"},
		{name: "LC_MESSAGES wins over LANG", arg: "auto", lcMessages: "zh_TW.UTF-8", lang: "en_US.UTF-8"},
		{name: "non-Chinese LC_MESSAGES wins", arg: "auto", lcMessages: "fr_FR.UTF-8", lang: "zh_CN.UTF-8", wantEnglish: true},
		{name: "falls back to LANG", arg: "auto", lang: "ZH_HK.UTF-8"},
		{name: "empty argument detects locale", lang: "zh_SG.UTF-8"},
		{name: "auto with empty environment", arg: "auto", wantEnglish: true},
		{name: "empty argument and environment", wantEnglish: true},
		{name: "unsupported language", arg: "fr", lcAll: "en_US.UTF-8", wantErr: true},
		{name: "locale is not a language flag", arg: "zh_CN.UTF-8", lang: "zh_CN.UTF-8", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("LC_ALL", tt.lcAll)
			t.Setenv("LC_MESSAGES", tt.lcMessages)
			t.Setenv("LANG", tt.lang)

			english, err := language(tt.arg)
			if (err != nil) != tt.wantErr {
				t.Fatalf("language(%q) error = %v, wantErr %t", tt.arg, err, tt.wantErr)
			}
			if err == nil && english != tt.wantEnglish {
				t.Errorf("language(%q) English = %t, want %t", tt.arg, english, tt.wantEnglish)
			}
		})
	}
}

func TestProjectCycle(t *testing.T) {
	count := 0
	err := cycleProjects([]string{"one", "gone", "two"}, func(root string, n int) (string, error) {
		count++
		switch count {
		case 1:
			return nextProject, nil
		case 2:
			return "", errors.New("offline")
		case 3:
			if root != "two" || n != 1 {
				t.Fatal(root, n)
			}
			return "", nil
		default:
			t.Fatal("loop")
			return "", nil
		}
	})
	if err != nil || count != 3 {
		t.Fatal(err, count)
	}
	count = 0
	err = cycleProjects([]string{"one", "two"}, func(string, int) (string, error) {
		count++
		if count == 1 {
			return nextProject, nil
		}
		if count > 3 {
			t.Fatal("unbounded offline retry")
		}
		return "", errors.New("offline")
	})
	if err == nil || count != 3 {
		t.Fatal(err, count)
	}
}

func TestDirectProjectSwitch(t *testing.T) {
	var visited []string
	err := cycleProjects([]string{"/one", "/two", "/three"}, func(root string, skipped int) (string, error) {
		visited = append(visited, root)
		if len(visited) == 1 {
			return "/three", nil
		}
		return "", nil
	})
	if err != nil || len(visited) != 2 || visited[1] != "/three" {
		t.Fatal(err, visited)
	}
}

func TestProjectDisappears(t *testing.T) {
	calls := 0
	err := cycleProjects([]string{"/one", "/two", "/three"}, func(root string, skipped int) (string, error) {
		calls++
		if calls == 1 {
			return "/two", nil
		}
		if root == "/two" {
			return "", errors.New("disconnected")
		}
		if root != "/one" || skipped != 1 {
			t.Fatal(root, skipped)
		}
		return "", nil
	})
	if err != nil || calls != 3 {
		t.Fatal(err, calls)
	}
}
