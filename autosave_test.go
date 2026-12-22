package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUniquePath(t *testing.T) {
	dir := t.TempDir()
	if got := uniquePath(dir, "a.txt"); got != filepath.Join(dir, "a.txt") {
		t.Fatal(got)
	}
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644)
	if got := uniquePath(dir, "a.txt"); got != filepath.Join(dir, "a (1).txt") {
		t.Fatal(got)
	}
}

func TestSenderDirName(t *testing.T) {
	cases := map[string]string{
		"张三":      "张三",
		"a/b:c":   "a_b_c",
		"bob. ":   "bob",
		"":        "7",
		"  ":      "7",
		"con":     "_con",
		"NUL.txt": "_NUL.txt",
	}
	for in, want := range cases {
		if got := senderDirName(7, in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
