package app

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func desktopWorkspaceLaunchers(openPath func(string) error) workspaceLaunchers {
	return workspaceLaunchers{find: installedWorkspaceApps, launch: func(app workspaceApp, root string) error {
		return launchWorkspace(app, root, installedWorkspaceApps, openPath)
	}}
}

// Only fixed application registrations and known installation locations.
// No executable probes, recursive search, PATH lookup, or working-dir lookup.
func installedWorkspaceApps(root string) []workspaceApp {
	paths := workspaceLocations{}
	add := func(kind workspaceAppKind, base, file string) {
		if workspaceLocalPath(base) {
			paths[kind] = append(paths[kind], filepath.Join(base, file))
		}
	}
	windowsDir, _ := windows.GetWindowsDirectory()
	add(openExplorer, windowsDir, "explorer.exe")
	local, _ := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	add(openTerminal, local, `Microsoft\WindowsApps\wt.exe`)
	for _, reg := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		read := func(subkey, name string) string {
			k, err := registry.OpenKey(reg, subkey, registry.QUERY_VALUE)
			if err != nil {
				return ""
			}
			defer k.Close()
			path, _, _ := k.GetStringValue(name)
			return strings.Trim(strings.TrimSpace(path), `"`)
		}
		for kind, name := range map[workspaceAppKind]string{openVSCode: "Code.exe", openStudio: "devenv.exe"} {
			file := read(`SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+name, "")
			if strings.EqualFold(filepath.Base(file), name) {
				paths[kind] = append(paths[kind], file)
			}
		}
		add(openGitBash, read(`SOFTWARE\GitForWindows`, "InstallPath"), "git-bash.exe")
	}
	add(openVSCode, local, `Programs\Microsoft VS Code\Code.exe`)
	add(openGitBash, local, `Programs\Git\git-bash.exe`)
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86} {
		base, _ := windows.KnownFolderPath(folder, 0)
		add(openVSCode, base, `Microsoft VS Code\Code.exe`)
		add(openGitBash, base, `Git\git-bash.exe`)
		for _, year := range []string{"18", "2022", "2019"} {
			for _, edition := range []string{"Community", "Professional", "Enterprise", "Preview"} {
				add(openStudio, base, filepath.Join("Microsoft Visual Studio", year, edition, `Common7\IDE\devenv.exe`))
			}
		}
	}
	return workspaceOptions(root, paths, func(file string) bool {
		if filepath.Base(file) == "wt.exe" {
			// App execution aliases in WindowsApps are reparse points, not regular files.
			ptr, err := windows.UTF16PtrFromString(file)
			if err != nil {
				return false
			}
			attr, err := windows.GetFileAttributes(ptr)
			return err == nil && attr&windows.FILE_ATTRIBUTE_DIRECTORY == 0
		}
		info, err := os.Stat(file)
		return err == nil && info.Mode().IsRegular()
	})
}
