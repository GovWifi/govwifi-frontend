package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListRotatedFiles(t *testing.T) {
	dir := t.TempDir()

	mustWrite := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	mustWrite("govwifi.rotated.1700000000")
	mustWrite("govwifi.rotated.1699999999")
	mustWrite("govwifi.rotated")          // no timestamp — ignore
	mustWrite("govwifi.rotated.notanumber") // ignore
	mustWrite("govwifi.log")              // active log — ignore
	mustWrite("other.rotated.1")          // wrong prefix — ignore
	if err := os.Mkdir(filepath.Join(dir, "govwifi.rotated.1"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	got, err := listRotatedFiles(dir)
	if err != nil {
		t.Fatalf("listRotatedFiles: %v", err)
	}

	want := []string{
		filepath.Join(dir, "govwifi.rotated.1699999999"),
		filepath.Join(dir, "govwifi.rotated.1700000000"),
	}
	if len(got) != len(want) {
		t.Fatalf("got %d paths %v, want %d %v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("path[%d]=%q, want %q", i, got[i], want[i])
		}
	}
}

func TestRotatedNamePattern(t *testing.T) {
	cases := []struct {
		name string
		ok   bool
	}{
		{"govwifi.rotated.1700000000", true},
		{"govwifi.rotated.0", true},
		{"govwifi.rotated", false},
		{"govwifi.rotated.", false},
		{"govwifi.rotated.abc", false},
		{"govwifi.rotated.1700000000.extra", false},
		{"xgovwifi.rotated.1", false},
	}

	for _, tc := range cases {
		if got := rotatedNamePattern.MatchString(tc.name); got != tc.ok {
			t.Errorf("MatchString(%q)=%v, want %v", tc.name, got, tc.ok)
		}
	}
}
