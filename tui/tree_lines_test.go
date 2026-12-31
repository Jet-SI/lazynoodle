package tui

import (
	"slices"
	"testing"
)

func TestTreePrefixes(t *testing.T) {
	nodes := []treeEntry{
		{Key: "a"},
		{Key: "b", Parent: "a"},
		{Key: "c", Parent: "b"},
		{Key: "d", Parent: "b"},
		{Key: "e", Parent: "a"},
		{Key: "f", Parent: "e"},
		{Key: "g"},
		{Key: "h", Parent: "g"},
		{Key: "i", Parent: "missing"},
		{Key: "j", Parent: "i"},
	}
	want := []string{
		"",
		"├─ ",
		"│  ├─ ",
		"│  └─ ",
		"└─ ",
		"   └─ ",
		"",
		"└─ ",
		"",
		"└─ ",
	}
	if got := treePrefixes(nodes); !slices.Equal(got, want) {
		t.Fatalf("treePrefixes() = %q, want %q", got, want)
	}
	if got := treePrefixes(nil); len(got) != 0 {
		t.Fatalf("treePrefixes(nil) = %q, want no lines", got)
	}
}
