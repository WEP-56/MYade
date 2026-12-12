package workspace

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestGitCommandDoesNotCreateConsole(t *testing.T) {
	for _, args := range [][]string{
		{"status", "--porcelain=v1"},
		{"diff", "--", "a file.txt"},
		{"add", "--", "a file.txt"},
		{"restore", "--staged", "--", "a file.txt"},
		{"commit", "-m", "message"},
	} {
		t.Run(args[0], func(t *testing.T) {
			cmd := gitCommand(t.Context(), t.TempDir(), args...)
			attr := cmd.SysProcAttr
			if attr == nil || attr.CreationFlags&windows.CREATE_NO_WINDOW == 0 || !attr.HideWindow {
				t.Fatalf("expected Git to run without a console, got %+v", attr)
			}
		})
	}
}
