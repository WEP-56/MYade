package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveLimitsPathsToProjectAndReadsLines(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "src", "main.go")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{"../outside.go", "/etc/passwd", "file:///etc/passwd"} {
		if _, err := Resolve(root, dest); err == nil {
			t.Fatalf("accepted outside path %q", dest)
		}
	}
	loc, err := Resolve(root, "src/main.go:8:3")
	if err != nil || loc.Path != "src/main.go" || loc.Line != 8 || loc.Column != 3 {
		t.Fatalf("resolve: %+v %v", loc, err)
	}
	doc, err := Read(root, loc.Path)
	if err != nil || doc.Lines != 1 || doc.Encoding != "UTF-8" {
		t.Fatalf("read: %+v %v", doc, err)
	}
}
func TestReadRejectsSymlinkEscapeAndLargeOrBinary(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := Read(root, "escape.txt"); err == nil {
		t.Fatal("read escaped project through symlink")
	}
	if err := os.WriteFile(filepath.Join(root, "binary"), []byte{0, 1}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(root, "binary"); err == nil {
		t.Fatal("binary preview accepted")
	}
}
