package workspace

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A short-lived, name-only snapshot for one opening of the @ menu.
// Bound work by entries *visited*, including excluded names, not hits.
const (
	referenceEntries = 4096
	referenceDirs    = 256
	referenceDepth   = 12
)

type ReferenceList struct {
	Paths     []string
	Truncated bool
}

var errReference = errors.New("请选择当前工作区内可访问的普通文件")

func referenceName(name string) bool {
	if name == "" || name[0] == '.' || !utf8.ValidString(name) || !filepath.IsLocal(name) ||
		strings.ContainsAny(name, ":/\\") || strings.TrimRight(name, ". ") != name ||
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }) >= 0 {
		return false
	}
	n := strings.ToLower(name)
	switch n {
	case "node_modules", "vendor", "target", "dist", "build", "out", "__pycache__", "venv", "appdata", "keychains", "library", "system volume information", "windows", "programdata", "program files", "program files (x86)":
		return false
	}
	switch filepath.Ext(n) {
	case ".pem", ".key", ".pfx", ".p12", ".ppk", ".jks", ".kdbx", ".keystore", ".env", ".token", ".crt":
		return false
	}
	for _, word := range []string{"credential", "secret", "password", "passwd", "id_rsa", "id_ecdsa", "id_ed25519", "id_dsa", "private_key", "private-key", "apikey", "api_key", "api-key", "access_token", "access-token", "api_token", "api-token", "refresh_token", "refresh-token"} {
		if strings.Contains(n, word) {
			return false
		}
	}
	switch strings.TrimSuffix(n, filepath.Ext(n)) {
	case "auth", "login", "tokens", "token", "cookies", "kubeconfig", "netrc", "known_hosts", "authorized_keys":
		return false
	}
	return true
}

func referenceRoot(root string) (*os.Root, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || strings.HasPrefix(filepath.ToSlash(root), "//") || filepath.Dir(root) == root || !referenceName(filepath.Base(root)) || !referenceParents(root) {
		return nil, errReference
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || referenceExcluded(info) {
		return nil, errReference
	}
	return os.OpenRoot(root)
}

// ReferenceInfo checks the actual local path, not its printed label. Reject
// links in every component, including in-project aliases to hidden directories.
// Repeat this check on selection and before the host hands a path to the CLI.
func ReferenceInfo(root, full string) (os.FileInfo, error) {
	rel, err := filepath.Rel(root, full)
	if err != nil || !filepath.IsLocal(rel) || filepath.Join(root, rel) != full {
		return nil, errReference
	}
	r, err := referenceRoot(root)
	if err != nil {
		return nil, errReference
	}
	defer r.Close()
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) > referenceDepth {
		return nil, errReference
	}
	name := ""
	for i, part := range parts {
		if !referenceName(part) {
			return nil, errReference
		}
		name = filepath.Join(name, part)
		info, err := r.Lstat(name)
		if err != nil || referenceExcluded(info) {
			return nil, errReference
		}
		if i == len(parts)-1 && info.Mode().IsRegular() {
			return info, nil
		}
		if !info.IsDir() {
			return nil, errReference
		}
	}
	return nil, errReference
}

func References(ctx context.Context, root string) (ReferenceList, error) {
	var result ReferenceList
	if err := ctx.Err(); err != nil {
		return result, err
	}
	r, err := referenceRoot(root)
	if err != nil {
		return result, err
	}
	defer r.Close()
	dirs := []string{"."}
	left := referenceEntries
	for i := 0; i < len(dirs) && left > 0; i++ {
		if err := ctx.Err(); err != nil {
			return ReferenceList{}, err
		}
		dir := dirs[i]
		info, err := r.Lstat(dir)
		if err != nil || !info.IsDir() || referenceExcluded(info) {
			continue
		}
		f, err := r.Open(dir)
		if err != nil {
			if i == 0 {
				return result, err
			}
			continue
		}
		for left > 0 {
			entries, readErr := f.ReadDir(min(64, left))
			left -= len(entries)
			for _, e := range entries {
				if err := ctx.Err(); err != nil {
					f.Close()
					return ReferenceList{}, err
				}
				if !referenceName(e.Name()) || referenceEntryExcluded(e) {
					continue
				}
				name := filepath.Join(dir, e.Name())
				if e.IsDir() {
					if len(dirs) >= referenceDirs || strings.Count(filepath.ToSlash(name), "/")+1 >= referenceDepth {
						result.Truncated = true
						continue
					}
					dirs = append(dirs, name)
				} else if e.Type().IsRegular() {
					result.Paths = append(result.Paths, filepath.ToSlash(name))
				}
			}
			if readErr != nil || len(entries) == 0 {
				if readErr != nil && !errors.Is(readErr, io.EOF) {
					result.Truncated = true
				}
				break
			}
		}
		f.Close()
	}
	result.Truncated = result.Truncated || left == 0
	slices.Sort(result.Paths)
	return result, nil
}
