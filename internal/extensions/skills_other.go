//go:build !windows

package extensions

import "os"

func skillLink(info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
