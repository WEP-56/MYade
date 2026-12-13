//go:build !windows

package app

func desktopWorkspaceLaunchers(func(string) error) workspaceLaunchers { return workspaceLaunchers{} }
