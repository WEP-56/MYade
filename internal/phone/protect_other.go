//go:build !windows

package phone

// Non-Windows development uses the per-user directory and 0600 file.
func seal(b []byte) ([]byte, error)   { return b, nil }
func unseal(b []byte) ([]byte, error) { return b, nil }
