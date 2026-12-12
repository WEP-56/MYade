package workspace

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// DocumentType is an allowlist, not the OS registry of launchable types.
// Scripts, shortcuts, application bundles and unknown types stay in MYade.
func DocumentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt", ".md", ".markdown", ".rst", ".log", ".json", ".yaml", ".yml", ".toml",
		".csv", ".tsv", ".go", ".rs", ".c", ".cpp", ".h", ".hpp", ".css":
		return "text/plain; charset=utf-8"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".pdf":
		return "application/pdf"
	}
	return ""
}

// DocumentPath rechecks a workspace-relative name at click time. Showing a
// file in its containing folder never starts it; opening it is more limited.
func DocumentPath(root, name string, open bool) (string, error) {
	local, err := filepath.Localize(name)
	if err != nil || local == "." || strings.ContainsAny(name, ":\\") ||
		!filepath.IsAbs(root) || strings.HasPrefix(filepath.ToSlash(root), "//") {
		return "", errors.New("请选择本机工作区内的文件")
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return "", errors.New("工作区不存在或无法访问")
	}
	defer r.Close()
	info, err := r.Lstat(local)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("文件不存在、无法访问或不是普通文件")
	}
	full := filepath.Join(root, local)
	if !open {
		return full, nil
	}
	unsupported := errors.New("此文件不支持用系统默认应用打开，请在文件管理器中定位")
	expected := DocumentType(name)
	if expected == "" || info.Mode()&0111 != 0 {
		return "", unsupported
	}
	f, err := r.Open(local)
	if err != nil {
		return "", errors.New("无法读取此文件")
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, 512))
	if err != nil || http.DetectContentType(head) != expected {
		return "", unsupported
	}
	if strings.HasPrefix(expected, "text/") {
		text := bytes.TrimSpace(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf")))
		if bytes.HasPrefix(text, []byte("#!")) || bytes.HasPrefix(text, []byte("MZ")) ||
			bytes.HasPrefix(text, []byte("[Desktop Entry]")) || bytes.HasPrefix(text, []byte("[InternetShortcut]")) {
			return "", unsupported
		}
	}
	return full, nil
}
