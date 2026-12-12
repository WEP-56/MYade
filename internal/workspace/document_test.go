package workspace

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDocumentPath(t *testing.T) {
	root := t.TempDir()
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, contents string
		open           bool
	}{
		{"示例 %20#L2.MD", "正常文档", true},
		{"main.go", "package main", true},
		{"figure.PNG", pic.String(), true},
		{"report.pdf", "%PDF-1.7\n", true},
		{"wrong.png", "not an image", false},
		{"wrong.txt", "MZ\x90\x00", false},
		{"unknown", "text", false},
		{"app.exe", "binary", false},
		{"cmd.bat", "text", false},
		{"script.ps1", "text", false},
		{"app.js", "text", false},
		{"shell.txt", "#!/bin/sh", false},
		{"shortcut.lnk", "text", false},
		{"shortcut.url", "text", false},
		{"shortcut.txt", "[Desktop Entry]", false},
	} {
		path := filepath.Join(root, tc.name)
		if err := os.WriteFile(path, []byte(tc.contents), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := DocumentPath(root, tc.name, false); err != nil || got != path {
			t.Fatalf("cannot reveal %q: %q %v", tc.name, got, err)
		}
		if got, err := DocumentPath(root, tc.name, true); (err == nil) != tc.open || (tc.open && got != path) {
			t.Fatalf("open %q: %q %v", tc.name, got, err)
		}
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(root, "main.go"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := DocumentPath(root, "main.go", true); err == nil {
			t.Fatal("opened executable text")
		}
	}
}

func TestDocumentPathRejectsEscapes(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	dst := filepath.Join(outside, "example.txt")
	if err := os.WriteFile(dst, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(name string) {
		t.Helper()
		for _, open := range []bool{false, true} {
			if _, err := DocumentPath(root, name, open); err == nil {
				t.Fatalf("accepted %q", name)
			}
		}
	}
	for _, name := range []string{".", "../example.txt", dst, "gone.txt", "data:text/plain,foo.txt", "//host/file.txt", "file.txt:stream.txt"} {
		check(name)
	}
	if err := os.Symlink(dst, filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	check("link.txt")
	if err := os.Symlink(outside, filepath.Join(root, "dir")); err != nil {
		t.Fatal(err)
	}
	check("dir/example.txt")
}
