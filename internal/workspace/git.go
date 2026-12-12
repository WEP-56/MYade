package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Change struct {
	Path, Original, Code        string
	Added, Deleted              int
	Staged, Untracked, Conflict bool
}
type GitSnapshot struct {
	Branch         string
	Files          int
	Changes        []Change
	Added, Deleted int
}

func gitCommand(ctx context.Context, root string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.SysProcAttr = gitProcessAttributes()
	cmd.Dir = root
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0")
	return cmd
}

func runGit(ctx context.Context, root string, args ...string) ([]byte, error) {
	out, err := gitCommand(ctx, root, args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("无法运行 Git：%w", err)
	}
	return out, nil
}
func GitStatus(ctx context.Context, root string) (GitSnapshot, error) {
	var snap GitSnapshot
	out, err := runGit(ctx, root, "status", "--porcelain=v1", "-z", "--branch", "--untracked-files=all")
	if err != nil {
		return snap, err
	}
	parts := bytes.Split(out, []byte{0})
	var entries []Change
	files := make(map[string]struct{})
	for i := 0; i < len(parts); i++ {
		if len(parts[i]) == 0 {
			continue
		}
		s := string(parts[i])
		if strings.HasPrefix(s, "## ") {
			branch := strings.TrimPrefix(s, "## ")
			if n := strings.Index(branch, "..."); n >= 0 {
				branch = branch[:n]
			}
			snap.Branch = branch
			continue
		}
		if len(s) < 4 {
			continue
		}
		x, y := s[0], s[1]
		f := Change{Path: filepath.ToSlash(s[3:]), Untracked: x == '?' && y == '?', Conflict: strings.Contains("DD AU UD UA DU AA UU", string([]byte{x, y}))}
		files[f.Path] = struct{}{}
		if x == 'R' || x == 'C' {
			if i+1 < len(parts) {
				i++
				f.Original = filepath.ToSlash(string(parts[i]))
			}
		}
		if f.Untracked || f.Conflict {
			entries = append(entries, f)
			continue
		}
		if x != ' ' {
			staged := f
			staged.Staged = true
			staged.Code = ""
			entries = append(entries, staged)
		}
		if y != ' ' {
			unstaged := f
			unstaged.Code = ""
			entries = append(entries, unstaged)
		}
	}
	snap.Files = len(files)
	snap.Changes = entries
	for i := range snap.Changes {
		f := &snap.Changes[i]
		if f.Untracked {
			b, e := osReadFile(root, filepath.FromSlash(f.Path))
			if e == nil {
				f.Code = untrackedDiff(f.Path, b)
				f.Added = countPrefix(f.Code, "+") - 1
				snap.Added += f.Added
			}
			continue
		}
		args := []string{"diff", "--no-ext-diff", "--no-color", "--no-renames"}
		if f.Staged {
			args = append(args, "--cached")
		}
		args = append(args, "--", f.Path)
		b, e := runGit(ctx, root, args...)
		if e != nil {
			return snap, e
		}
		f.Code = string(b)
		for _, line := range strings.Split(f.Code, "\n") {
			if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
				f.Added++
			}
			if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
				f.Deleted++
			}
		}
		snap.Added += f.Added
		snap.Deleted += f.Deleted
	}
	return snap, nil
}
func osReadFile(root, p string) ([]byte, error) {
	r, e := os.OpenRoot(root)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	return r.ReadFile(p)
}
func countPrefix(text, prefix string) int {
	n := 0
	for _, s := range strings.Split(text, "\n") {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}
func untrackedDiff(name string, b []byte) string {
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", name, len(lines))
	for _, line := range lines {
		out.WriteByte('+')
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}
func GitAdd(ctx context.Context, root string, paths ...string) error {
	args := append([]string{"add", "--"}, paths...)
	_, err := runGit(ctx, root, args...)
	return err
}
func GitUnstage(ctx context.Context, root string, paths ...string) error {
	args := append([]string{"restore", "--staged", "--"}, paths...)
	_, err := runGit(ctx, root, args...)
	return err
}
func GitDiscard(ctx context.Context, root, path string) error {
	snap, err := GitStatus(ctx, root)
	if err != nil {
		return err
	}
	var target *Change
	for i := range snap.Changes {
		if snap.Changes[i].Path == path {
			target = &snap.Changes[i]
			break
		}
	}
	if target == nil {
		return errors.New("变更已消失，请刷新")
	}
	if target.Staged {
		return errors.New("此文件包含已暂存内容，请先取消暂存")
	}
	if target.Untracked {
		return errors.New("不会删除未跟踪文件")
	}
	_, err = runGit(ctx, root, "restore", "--worktree", "--", path)
	return err
}
func GitCommit(ctx context.Context, root, message string) error {
	if strings.TrimSpace(message) == "" {
		return errors.New("请填写提交说明")
	}
	_, err := runGit(ctx, root, "commit", "-m", message)
	return err
}
