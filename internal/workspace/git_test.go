package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testGit(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}
func TestGitStatusStageUnstageCommitAndDiscard(t *testing.T) {
	root := t.TempDir()
	testGit(t, root, "init", "-b", "main")
	testGit(t, root, "config", "user.name", "MYade test")
	testGit(t, root, "config", "user.email", "myade@example.invalid")
	file := filepath.Join(root, "a file.txt")
	if err := os.WriteFile(file, []byte("one\ntwo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	testGit(t, root, "add", "--", "a file.txt")
	testGit(t, root, "commit", "-m", "initial")
	if err := os.WriteFile(file, []byte("one\nupdated\n"), 0600); err != nil {
		t.Fatal(err)
	}
	testGit(t, root, "add", "--", "a file.txt")
	if err := os.WriteFile(file, []byte("one\nworktree\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "new.txt"), []byte("new\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	snap, err := GitStatus(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Branch != "main" || snap.Files != 2 || len(snap.Changes) != 3 || snap.Added != 3 || snap.Deleted != 2 {
		t.Fatalf("snapshot: %+v", snap)
	}
	if !slices.ContainsFunc(snap.Changes, func(c Change) bool { return c.Path == "new.txt" && c.Untracked && c.Added == 1 }) {
		t.Fatalf("missing untracked file: %+v", snap.Changes)
	}
	snap, err = GitStatus(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(snap.Changes, func(c Change) bool { return c.Path == "a file.txt" && c.Staged }) {
		t.Fatalf("missing staged diff: %+v", snap.Changes)
	}
	if !slices.ContainsFunc(snap.Changes, func(c Change) bool {
		return c.Path == "a file.txt" && !c.Staged && strings.Contains(c.Code, "worktree")
	}) {
		t.Fatalf("missing unstaged diff alongside staged content: %+v", snap.Changes)
	}
	if err := GitUnstage(ctx, root, "a file.txt"); err != nil {
		t.Fatal(err)
	}
	if err := GitDiscard(ctx, root, "a file.txt"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil || strings.ReplaceAll(string(got), "\r\n", "\n") != "one\ntwo\n" {
		t.Fatalf("discard: %q %v", got, err)
	}
	if err := GitCommit(ctx, root, ""); err == nil {
		t.Fatal("empty message accepted")
	}
}
