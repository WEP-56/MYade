//go:build !windows

package workspace

import "syscall"

func gitProcessAttributes() *syscall.SysProcAttr { return nil }
