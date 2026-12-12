//go:build !windows

package app

// ClaimDesktop and BindDesktop leave non-Windows window behavior unchanged.
func ClaimDesktop() bool          { return true }
func (a *App) BindDesktop([]byte) {}
