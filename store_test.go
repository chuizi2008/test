package main

import "testing"

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:7457":           "127.0.0.1:7457",
		" http://127.0.0.1:7457/ ": "127.0.0.1:7457",
		"ws://10.0.0.8:7457":       "10.0.0.8:7457",
	}
	for in, want := range cases {
		if got := normalizeHost(in); got != want {
			t.Fatalf("normalizeHost(%q)=%q want %q", in, got, want)
		}
	}
}

func TestParseAvatar(t *testing.T) {
	letter, bg, fg := parseAvatar("fonts:/#2a4745/#2f51cc/所", "所有人")
	if letter != "所" || bg != "#2a4745" || fg != "#2f51cc" {
		t.Fatalf("got %s %s %s", letter, bg, fg)
	}
	letter, bg, fg = parseAvatar("", "阿毛")
	if letter != "阿" || bg != "#1145a4" || fg != "#ffffff" {
		t.Fatalf("fallback %s %s %s", letter, bg, fg)
	}
}

func TestSafeName(t *testing.T) {
	if got := safeName(`..\secret.txt`, "id.bin"); got != "secret.txt" {
		t.Fatalf("got %s", got)
	}
	if got := safeName("", "abc.png"); got != "abc.png" {
		t.Fatalf("got %s", got)
	}
}
