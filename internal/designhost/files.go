package designhost

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// A renderer path is not an ambient filesystem grant. It must name a design
// within a workspace the native app supplied. Use os.Root for each operation,
// including destructive ones, so symlinks cannot leave that workspace.
type target struct{ root, rel string }

func (p target) absolute() string { return filepath.Join(p.root, p.rel) }
func same(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
func isBundle(name string) bool { return strings.EqualFold(filepath.Ext(name), ".vetd") }
func isDesignOrPackage(name string) bool {
	return isBundle(name) || strings.EqualFold(filepath.Ext(name), ".vetdz")
}
func bundlePart(rel string) bool {
	for _, s := range strings.Split(filepath.ToSlash(rel), "/") {
		if isBundle(s) || strings.HasSuffix(s, ".vetd.d") {
			return true
		}
	}
	return false
}

var imageDir = regexp.MustCompile(`-frames(-[0-9]+)?$`)

func (p target) export() bool {
	dir, file := filepath.Split(p.rel)
	if dir == "" {
		return strings.HasSuffix(file, ".pdf") || imageDir.MatchString(file)
	}
	dir = filepath.Clean(dir)
	return filepath.Base(dir) == dir && imageDir.MatchString(dir) && strings.HasSuffix(file, ".png")
}
func (p target) design() bool {
	return bundlePart(p.rel) || isBundle(p.root) || strings.HasSuffix(p.rel, ".vetd.migrating")
}
func (h *Host) scope(path string, allowScan bool) (target, error) {
	if !filepath.IsAbs(path) || strings.Contains(path, "\x00") {
		return target{}, errScope
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".." {
			return target{}, errScope
		}
	}
	h.mu.Lock()
	roots := h.projects
	h.mu.Unlock()
	var p target
	for _, root := range roots {
		rel, err := filepath.Rel(root, path)
		if err == nil && filepath.IsLocal(rel) && len(root) > len(p.root) {
			p = target{root, rel}
		}
	}
	if p.root == "" {
		return target{}, errScope
	}
	if !allowScan && !p.design() && !isDesignOrPackage(p.rel) && !p.export() {
		return target{}, errScope
	}
	return p, p.check()
}

func (p target) check() error {
	if !filepath.IsLocal(p.rel) || strings.ContainsAny(p.rel, ":\x00") {
		return errScope
	}
	if p.rel == "." {
		return nil
	}
	// External helpers (Vite and history) need native absolute paths. Never
	// follow an alias from a selected bundle to a different project.
	current := p.root
	for _, part := range strings.Split(filepath.ToSlash(p.rel), "/") {
		if part == ".." || strings.EqualFold(part, ".git") || strings.EqualFold(part, "node_modules") {
			return errScope
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() && !info.IsDir() {
			return errScope
		}
	}
	return nil
}
func (p target) stat() (fs.FileInfo, error) {
	r, err := os.OpenRoot(p.root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Stat(p.rel)
}
func readLimited(r *os.Root, name string) ([]byte, error) {
	f, err := r.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	const maxFile = 64 << 20
	if !info.Mode().IsRegular() || info.Size() > maxFile {
		return nil, errors.New("请选择不超过 64 MB 的设计文件")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if len(b) > maxFile {
		return nil, errors.New("文件过大")
	}
	return b, err
}
func writeFile(r *os.Root, name string, b []byte, exclusive bool) error {
	dir := filepath.Dir(name)
	if err := r.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp := name
	if !exclusive {
		tmp = filepath.Join(dir, ".myade-"+rand.Text()+".tmp")
	}
	f, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && !exclusive {
		err = r.Rename(tmp, name)
	}
	if err != nil {
		r.Remove(tmp)
	}
	return err
}

type array []json.RawMessage

func (a array) at(i int) string {
	var s string
	if i < len(a) {
		_ = json.Unmarshal(a[i], &s)
	}
	return s
}
func (a array) bytes() ([]byte, error) {
	if len(a) < 2 {
		return nil, errors.New("缺少文件内容")
	}
	var s string
	if err := json.Unmarshal(a[1], &s); err != nil {
		return nil, err
	}
	switch a.at(2) {
	case "base64":
		return base64.StdEncoding.DecodeString(s)
	case "utf8", "":
		return []byte(s), nil
	}
	return nil, errors.New("文件编码不可用")
}
func (h *Host) fileRPC(ctx context.Context, method string, args json.RawMessage) (any, error) {
	var a array
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, err
	}
	ns, op, _ := strings.Cut(method, ".")
	storage := ns == "storage"
	path := a.at(0)
	var p target
	var err error
	if storage {
		p = target{filepath.Join(h.dir, "state"), filepath.FromSlash(path)}
		if op == "list" && p.rel == "" {
			p.rel = "."
		}
		if err = p.check(); err != nil {
			return nil, err
		}
	} else {
		switch op {
		case "watchDirectory":
			return h.watch(ctx, a)
		case "saveAs":
			if h.opts.SaveAs == nil {
				return nil, errors.New("系统另存为不可用")
			}
			b, err := a.bytes()
			if err != nil {
				return nil, err
			}
			dest, err := h.opts.SaveAs(ctx, filepath.Base(path))
			if err != nil || dest == "" {
				return nil, err
			}
			if !filepath.IsAbs(dest) {
				return nil, errScope
			}
			r, err := os.OpenRoot(filepath.Dir(dest))
			if err != nil {
				return nil, err
			}
			defer r.Close()
			if err = writeFile(r, filepath.Base(dest), b, false); err != nil {
				return nil, err
			}
			return filepath.ToSlash(dest), nil
		}
		p, err = h.scope(path, op == "listFilesRecursive" || op == "readDir")
		if err != nil {
			return nil, err
		}
	}
	r, err := os.OpenRoot(p.root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	switch op {
	case "stat":
		info, err := r.Stat(p.rel)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return metadata(p.absolute(), info), nil
	case "readDir":
		entries, err := fs.ReadDir(r.FS(), filepath.ToSlash(p.rel))
		if err != nil {
			return nil, err
		}
		list := []map[string]any{}
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 || (!p.design() && !isDesignOrPackage(entry.Name()) && !strings.HasSuffix(entry.Name(), ".vetd.d")) {
				continue
			}
			if info, err := entry.Info(); err == nil {
				list = append(list, metadata(filepath.Join(p.absolute(), entry.Name()), info))
			}
		}
		return list, nil
	case "listFilesRecursive", "list":
		return findFiles(ctx, r, p, a, storage)
	case "readFile", "readBinaryFile":
		if !storage && !p.design() && !isDesignOrPackage(p.rel) {
			return nil, errScope
		}
		b, err := readLimited(r, p.rel)
		if storage && errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if storage {
			if a.at(1) == "base64" {
				return base64.StdEncoding.EncodeToString(b), nil
			}
			return string(b), nil
		}
		if op == "readBinaryFile" {
			typ := mime.TypeByExtension(filepath.Ext(p.rel))
			if typ == "" {
				typ = "application/octet-stream"
			}
			return map[string]any{"data": base64.StdEncoding.EncodeToString(b), "size": len(b), "mimeType": typ}, nil
		}
		return map[string]string{"content": string(b), "encoding": "utf8"}, nil
	}
	if p.rel == "." {
		return nil, errScope
	}
	if op == "writeFile" {
		export := !storage && !p.design() && p.export()
		if !storage && !p.design() && !export {
			return nil, errScope
		}
		if export && a.at(2) != "base64" {
			return nil, errScope
		}
		b, err := a.bytes()
		if err != nil {
			return nil, err
		}
		if err = writeFile(r, p.rel, b, export); err != nil {
			return nil, err
		}
		if storage {
			return map[string]any{"revision": rand.Text(), "changedPaths": []string{path}}, nil
		}
		return nil, nil
	}
	if !storage && !p.design() {
		return nil, errScope
	}
	switch op {
	case "createDirectory":
		return nil, r.MkdirAll(p.rel, 0755)
	case "remove", "delete":
		// The gallery archives designs without deleting their bundle. Recursive
		// removal is only for the Vite-generated export directory.
		if !storage && filepath.Base(p.rel) == ".vetd-build" {
			return nil, r.RemoveAll(p.rel)
		}
		return nil, r.Remove(p.rel)
	case "rename", "move":
		if storage {
			return nil, errScope
		}
		dest := a.at(1)
		if op == "move" {
			dest = filepath.Join(dest, filepath.Base(path))
		}
		q, err := h.scope(dest, false)
		if err != nil || !same(q.root, p.root) || !q.design() || q.rel == "." {
			return nil, errScope
		}
		if _, err = r.Lstat(q.rel); !errors.Is(err, fs.ErrNotExist) {
			return nil, fs.ErrExist
		}
		return nil, r.Rename(p.rel, q.rel)
	}
	return nil, errScope
}
func metadata(path string, i fs.FileInfo) map[string]any {
	return map[string]any{"name": filepath.Base(path), "path": filepath.ToSlash(path), "size": i.Size(), "isDirectory": i.IsDir(),
		"modifiedAt": i.ModTime().UnixMilli(), "createdAt": i.ModTime().UnixMilli()}
}
func findFiles(ctx context.Context, r *os.Root, p target, a array, storage bool) (any, error) {
	var opts struct{ Names, IgnoredDirectories []string }
	if len(a) > 1 {
		_ = json.Unmarshal(a[1], &opts)
	}
	ignored := append(opts.IgnoredDirectories, "node_modules", "dist", "build", "target", "vendor", "__pycache__")
	files := []map[string]string{}
	names := []string{}
	err := fs.WalkDir(r.FS(), filepath.ToSlash(p.rel), func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == filepath.ToSlash(p.rel) {
				return err
			}
			return nil
		}
		if path == filepath.ToSlash(p.rel) {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || slices.Contains(ignored, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if storage {
			names = append(names, path)
			return nil
		}
		if len(opts.Names) > 0 && !slices.Contains(opts.Names, d.Name()) {
			return nil
		}
		if !p.design() && !isDesignOrPackage(path) && !(d.Name() == "design.json" && bundlePart(path)) {
			return nil
		}
		rel, _ := filepath.Rel(p.rel, filepath.FromSlash(path))
		files = append(files, map[string]string{"name": d.Name(), "path": filepath.ToSlash(filepath.Join(p.root, path)), "relPath": filepath.ToSlash(rel)})
		if len(files) >= 10000 {
			return fs.SkipAll
		}
		return nil
	})
	if storage && errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if storage {
		return names, err
	}
	return files, err
}

// One pending request for all subscriptions, to avoid saturating WebView2's
// per-origin connection limit. No periodic filesystem scans on idle machines.
func (h *Host) watch(ctx context.Context, a array) (any, error) {
	var dirs []string
	if len(a) == 0 || json.Unmarshal(a[0], &dirs) != nil || len(dirs) == 0 || len(dirs) > 128 {
		return nil, errScope
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	defer w.Close()
	paths := map[string]string{}
	for _, dir := range dirs {
		p, err := h.scope(dir, false)
		if err != nil {
			return nil, err
		}
		if err = w.Add(p.absolute()); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		paths[p.absolute()] = dir
	}
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	changed := []string{}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return changed, nil
		case err := <-w.Errors:
			return nil, err
		case ev := <-w.Events:
			dir := paths[filepath.Dir(ev.Name)]
			if dir != "" && !slices.Contains(changed, dir) {
				changed = append(changed, dir)
				timer.Reset(60 * time.Millisecond)
			}
		}
	}
}
