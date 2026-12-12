package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func referenceExcluded(info os.FileInfo) bool {
	attr, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !ok || attr.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM|syscall.FILE_ATTRIBUTE_REPARSE_POINT) != 0
}

// A selected root can itself lie beneath a junction. Walk from the volume
// down, so no stat of a child follows an unchecked reparse point.
func referenceParents(root string) bool {
	volume := filepath.VolumeName(root)
	name := strings.TrimPrefix(strings.TrimPrefix(root, volume), string(filepath.Separator))
	if !filepath.IsLocal(name) {
		return false
	}
	parent := volume + string(filepath.Separator)
	parts := strings.Split(name, string(filepath.Separator))
	for _, part := range parts[:len(parts)-1] {
		parent = filepath.Join(parent, part)
		info, err := os.Lstat(parent)
		if err != nil || !info.IsDir() {
			return false
		}
		attr, ok := info.Sys().(*syscall.Win32FileAttributeData)
		if !ok || attr.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return false
		}
	}
	return true
}

// ReadDir already supplied these attributes; no extra per-file lookup.
func referenceEntryExcluded(e os.DirEntry) bool {
	info, err := e.Info()
	return err != nil || referenceExcluded(info)
}
