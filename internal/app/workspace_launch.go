package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type workspaceLaunchers struct {
	find   func(root string) []workspaceApp
	launch func(workspaceApp, string) error
}

type workspaceAppKind string

const (
	openVSCode   workspaceAppKind = "VS Code"
	openStudio   workspaceAppKind = "Visual Studio"
	openExplorer workspaceAppKind = "文件资源管理器"
	openTerminal workspaceAppKind = "终端"
	openGitBash  workspaceAppKind = "Git Bash"
)

type workspaceApp struct {
	kind          workspaceAppKind
	exe, solution string
}

func workspaceLocalPath(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(filepath.ToSlash(path), "//") && filepath.Clean(path) == path && !strings.ContainsAny(path, "\x00\r\n\"")
}

// devenv accepts a solution/project as its first argument. Never synthesize a
// /Command string or guess between solutions. Limit the check to a small root.
func studioTarget(root string) string {
	dir, err := os.Open(root)
	if err != nil {
		return ""
	}
	defer dir.Close()
	names, err := dir.Readdirnames(257)
	if err != nil || len(names) > 256 {
		return ""
	}
	var solutions, projects []string
	for _, name := range names {
		switch strings.ToLower(filepath.Ext(name)) {
		case ".sln", ".slnx":
			solutions = append(solutions, name)
		case ".csproj", ".vcxproj", ".fsproj", ".vbproj":
			projects = append(projects, name)
		}
	}
	if len(solutions) == 0 {
		solutions = projects
	}
	if len(solutions) != 1 {
		return ""
	}
	target := filepath.Join(root, solutions[0])
	if info, err := os.Lstat(target); err != nil || !info.Mode().IsRegular() || !workspaceLocalPath(target) {
		return ""
	}
	return target
}

type workspaceLocations map[workspaceAppKind][]string

func workspaceOptions(root string, paths workspaceLocations, exists func(string) bool) []workspaceApp {
	if !workspaceLocalPath(root) {
		return nil
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	var results []workspaceApp
	for _, kind := range []workspaceAppKind{openVSCode, openStudio, openExplorer, openTerminal, openGitBash} {
		for _, exe := range paths[kind] {
			if !workspaceLocalPath(exe) || !exists(exe) {
				continue
			}
			app := workspaceApp{kind: kind, exe: exe}
			if kind == openStudio {
				app.solution = studioTarget(root)
				if app.solution == "" {
					break
				}
			}
			results = append(results, app)
			break
		}
	}
	return results
}

// As in Kettu's main/editors.ts: direct program + argument vector, never a
// shell command. Keep the folder out of Windows Terminal's command syntax
// entirely (even a literal semicolon separates wt subcommands).
func workspaceCommand(app workspaceApp, root string) *exec.Cmd {
	switch app.kind {
	case openVSCode:
		return exec.Command(app.exe, root)
	case openStudio:
		return exec.Command(app.exe, app.solution)
	case openTerminal:
		cmd := exec.Command(app.exe, "-d", ".")
		cmd.Dir = root
		return cmd
	case openGitBash:
		cmd := exec.Command(app.exe)
		cmd.Dir = root
		return cmd
	default:
		return nil
	}
}

func launchWorkspace(app workspaceApp, root string, find func(string) []workspaceApp, openPath func(string) error) error {
	// Check the exact choice again after the click. Never retry with a guessed
	// application or redirect a removed project to a different directory.
	unavailable := errors.New("应用或目录不可用")
	if !workspaceLocalPath(root) || !slices.Contains(find(root), app) {
		return unavailable
	}
	if app.kind == openExplorer {
		return openPath(root)
	}
	cmd := workspaceCommand(app, root)
	if cmd == nil {
		return unavailable
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
