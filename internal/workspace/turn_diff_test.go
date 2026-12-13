package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func turnWrite(t *testing.T, root, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestTurnDiffNetChanges(t *testing.T) {
	root := t.TempDir()
	testGit(t, root, "init", "-b", "main")
	testGit(t, root, "config", "user.name", "MYade test")
	testGit(t, root, "config", "user.email", "myade@example.invalid")
	turnWrite(t, root, "outside.txt", "one")
	dir := filepath.Join(root, "sub")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.go", "deleted.go", "staged.go", "dirty.go", "untouched.go", "clean.go"} {
		turnWrite(t, dir, name, "one\ntwo\n")
	}
	testGit(t, root, "add", ".")
	testGit(t, root, "commit", "-m", "base")
	turnWrite(t, dir, "dirty.go", "my work\ntwo\n")
	turnWrite(t, dir, "untouched.go", "leave me alone\n")
	turnWrite(t, dir, "staged.go", "my staged work\n")
	testGit(t, dir, "add", "staged.go")
	turnWrite(t, dir, "未跟踪 1.txt", "already there\n")
	turnWrite(t, dir, "before.txt", "untracked\n")
	before := CaptureTurn(t.Context(), dir)
	if before == nil {
		t.Fatal("missing baseline")
	}
	if diff := before.Compare(t.Context(), nil); diff != nil {
		t.Fatalf("unchanged turn: %+v", diff)
	}
	turnWrite(t, root, "outside.txt", "two")
	turnWrite(t, dir, "dirty.go", "my work\nreplaced\n")
	turnWrite(t, dir, "staged.go", "my staged work\nnext\n")
	turnWrite(t, dir, "clean.go", "one\r\nchanged\r\n")
	turnWrite(t, dir, "未跟踪 1.txt", "already there\nnew\n")
	turnWrite(t, dir, "-new.txt", "first\nsecond\n")
	turnWrite(t, dir, ".env", "ignored\n")
	turnWrite(t, dir, "credentials.json", "ignored\n")
	if err := os.Remove(filepath.Join(dir, "deleted.go")); err != nil {
		t.Fatal(err)
	}
	testGit(t, dir, "add", "before.txt", "dirty.go")
	testGit(t, dir, "commit", "-m", "during task")
	diff := before.Compare(t.Context(), nil)
	if diff == nil || len(diff.Files) != 6 || diff.Partial {
		t.Fatalf("unexpected diff: %+v", diff)
	}
	want := map[string][2]int{"dirty.go": {1, 1}, "staged.go": {1, 0}, "deleted.go": {0, 2}, "clean.go": {1, 1}, "未跟踪 1.txt": {1, 0}, "-new.txt": {2, 0}}
	for _, f := range diff.Files {
		if want[f.Path] != [2]int{f.Added, f.Deleted} || f.Code == "" || strings.Contains(f.Code, "my work") || strings.Contains(f.Code, "already there") || strings.Contains(f.Code, "my staged") {
			t.Errorf("unrelated or inaccurate change: %+v", f)
		}
	}
	diff = before.Compare(t.Context(), func(name string) bool { return name == "dirty.go" })
	if diff == nil || len(diff.Files) != 1 || !strings.Contains(diff.Files[0].Code, "-two\n+replaced") {
		t.Fatalf("scope: %+v", diff)
	}
}
func TestTurnDiffBounds(t *testing.T) {
	dir := t.TempDir()
	if b := CaptureTurn(t.Context(), dir); b != nil {
		t.Fatal("not a repository")
	}
	testGit(t, dir, "init", "-b", "main")
	before := CaptureTurn(t.Context(), dir)
	turnWrite(t, dir, "binary.dat", "\x00bin")
	turnWrite(t, dir, "large.txt", strings.Repeat("a", maxTurnFile+1))
	turnWrite(t, dir, "token.txt", "private\n")
	if diff := before.Compare(t.Context(), nil); diff != nil {
		t.Fatalf("binary or excluded data: %+v", diff)
	}
	turnWrite(t, dir, "many.txt", strings.Repeat("unchanged\n", 450))
	diff := before.Compare(t.Context(), nil)
	if diff == nil || !diff.Partial || len(diff.Files) != 1 || !diff.Files[0].Truncated || diff.Files[0].Added != 450 {
		t.Fatalf("bounds: %+v", diff)
	}
}
