package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReferenceSnapshotLimits(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"read me.md", "src/a.go", "src/图.png", ".ssh/foo", "src/.config/auth", "src/.env.local", "src/id_rsa", "src/credentials.json", "secret.yaml", "src/cert.pem", "src/password.txt", "node_modules/pkg/readme.md", strings.Repeat("x/", referenceDepth) + "too-deep.md"} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := References(t.Context(), root)
	if err != nil || !got.Truncated || !slices.Equal(got.Paths, []string{"read me.md", "src/a.go", "src/图.png"}) {
		t.Fatalf("visible snapshot: %v %v", got, err)
	}
	for _, name := range []string{"../outside.txt", "src/a.go:Zone.Identifier", "src/.env.local", "src", "src/id_rsa", "src/credentials.json", "src/cert.pem", "secret.yaml", "src/a.go."} {
		if _, err := ReferenceInfo(root, filepath.Join(root, name)); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if _, err := ReferenceInfo(root, filepath.Join(root, "src", "a.go")); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"", ".", "//remote/path", filepath.VolumeName(root) + string(filepath.Separator)} {
		if _, err := References(t.Context(), root); err == nil {
			t.Error("accepted root", root)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := References(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation", err)
	}
}

func TestReferenceRejectsSwappedDirectoryAndLinks(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	sub := filepath.Join(root, "src")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(sub, "file.txt")
	for _, dir := range []string{sub, out} {
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ReferenceInfo(root, full); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(sub, filepath.Join(root, ".parked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, sub); err != nil {
		t.Skipf("symlink not available: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, ".parked", "file.txt"), filepath.Join(root, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReferenceInfo(root, full); err == nil {
		t.Fatal("accepted swapped folder")
	}
	if _, err := ReferenceInfo(root, filepath.Join(root, "alias.txt")); err == nil {
		t.Fatal("accepted aliased file")
	}
	if got, err := References(t.Context(), root); err != nil || len(got.Paths) != 0 {
		t.Fatal("listed alias", got, err)
	}
}
