//go:build !windows

package workspace

import "os"

func referenceExcluded(info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func referenceParents(string) bool { return true }

func referenceEntryExcluded(e os.DirEntry) bool { return e.Type()&os.ModeSymlink != 0 }
