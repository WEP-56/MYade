package workspace

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// The GUI has no parent console. Keep background Git commands (including each
// per-file diff) from allocating a console or flashing a startup window.
func gitProcessAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW, HideWindow: true}
}
