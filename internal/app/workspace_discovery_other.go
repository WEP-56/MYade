//go:build !windows

package app

import (
	"os"
	"os/exec"
)

func localWorkspaceVolume(string) bool        { return true }
func workspaceRedirect(info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
func hideDiscoveryProcess(*exec.Cmd)          {}
