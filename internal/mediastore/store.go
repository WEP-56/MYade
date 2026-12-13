// Package mediastore materializes typed provider outputs in MYade's private
// attachment store. Never use this for a path found in Markdown or free text.
package mediastore

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"myade/internal/agent"
	"myade/internal/data"
)

var (
	errUnsafe  = errors.New("媒体文件不存在或路径不安全")
	errInvalid = errors.New("媒体格式不支持或文件已损坏")
	errSize    = errors.New("媒体超过大小限制（图片 16 MiB，视频 32 MiB）")
	errQuota   = errors.New("媒体附件已达本地上限，请先另存需要的文件并清理旧会话")
	idRE       = regexp.MustCompile("^[a-f0-9]{32}-[a-f0-9]{64}$")
	threadRE   = regexp.MustCompile("^[A-Za-z0-9_-]{1,160}$")
)

// Store belongs to one desktop. The directory is independent of the active
// workspace and the source agent, so reopening or forking keeps the same bytes.
type Store struct {
	dir     string
	mu      sync.Mutex
	closed  bool
	pending map[string]data.Attachment // written but not yet part of a durable history snapshot
}

func New(dir string) *Store { return &Store{dir: dir, pending: make(map[string]data.Attachment)} }

// Open only regular files directly inside an authorized directory. Reject
// symlinks at every component below the trusted base, including the file.
// Root also prevents races with path replacements from escaping that base.
func directory(base string, create bool, parts ...string) (*os.Root, error) {
	if !localPath(base) {
		return nil, errUnsafe
	}
	if create {
		if err := os.MkdirAll(base, 0700); err != nil {
			return nil, err
		}
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() {
		return nil, errUnsafe
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, errUnsafe
	}
	for _, name := range parts {
		if create {
			if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				root.Close()
				return nil, errUnsafe
			}
		}
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() {
			root.Close()
			return nil, errUnsafe
		}
		child, err := root.OpenRoot(name)
		root.Close()
		if err != nil {
			return nil, errUnsafe
		}
		root = child
	}
	return root, nil
}

func localPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && !strings.HasPrefix(filepath.ToSlash(path), "//") && !strings.ContainsAny(path[len(filepath.VolumeName(path)):], ":\x00\r\n")
}

func readFile(root *os.Root, name string, limit int64) ([]byte, error) {
	st, err := root.Lstat(name)
	if err != nil || !st.Mode().IsRegular() {
		return nil, errUnsafe
	}
	if st.Size() <= 0 || st.Size() > limit {
		return nil, errSize
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, errUnsafe
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(st, opened) || opened.Size() != st.Size() {
		return nil, errUnsafe
	}
	raw := make([]byte, st.Size()+1)
	n, err := io.ReadFull(f, raw)
	if n != int(st.Size()) || !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, errUnsafe
	}
	return raw[:n], nil
}

// As in Kettu's generated-image.ts, savedPath is a hint, not authorization.
// Codex may use its thread directory or the workspace generated_images fallback.
func codexImage(cwd string, m *agent.Media) ([]byte, error) {
	if !localPath(m.Path) || !threadRE.MatchString(m.ThreadID) {
		return nil, errUnsafe
	}
	name := filepath.Base(m.Path)
	if !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") {
		return nil, errUnsafe
	}
	base, parts := cwd, []string{"generated_images"}
	if filepath.Dir(m.Path) != filepath.Join(cwd, "generated_images") {
		base = os.Getenv("CODEX_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, errUnsafe
			}
			base = filepath.Join(home, ".codex")
		}
		if filepath.Dir(m.Path) != filepath.Join(base, "generated_images", m.ThreadID) {
			return nil, errUnsafe
		}
		parts = append(parts, m.ThreadID)
	}
	root, err := directory(base, false, parts...)
	if err != nil {
		return nil, errUnsafe
	}
	defer root.Close()
	return readFile(root, name, agent.MaxOutputImageBytes)
}

func (s *Store) root(create bool) (*os.Root, error) {
	if s == nil {
		return nil, errUnsafe
	}
	return directory(s.dir, create, "attachments", "generated")
}

func extension(mime string) string {
	switch mime {
	case "image/png", "image/gif", "image/webp", "video/mp4", "video/webm":
		return "." + strings.SplitN(mime, "/", 2)[1]
	case "image/jpeg":
		return ".jpg"
	}
	return ""
}

func (s *Store) path(id, mime string) string {
	return filepath.Join(s.dir, "attachments", "generated", id+extension(mime))
}

// File names never contain a provider identifier, user prompt or source name.
// Do not follow a hand-edited path from sessions.json, even for deletion.
func (s *Store) Owns(a data.Attachment) bool {
	return s != nil && idRE.MatchString(a.ID) && extension(a.MIME) != "" && a.Path == s.path(a.ID, a.MIME) && a.Kind == strings.SplitN(a.MIME, "/", 2)[0]
}

func (s *Store) Read(a data.Attachment) ([]byte, error) {
	if !s.Owns(a) {
		return nil, errUnsafe
	}
	root, err := s.root(false)
	if err != nil {
		return nil, errUnsafe
	}
	defer root.Close()
	limit := int64(agent.MaxOutputVideoBytes)
	if a.Kind == "image" {
		limit = agent.MaxOutputImageBytes
	}
	raw, err := readFile(root, filepath.Base(a.Path), limit)
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != a.Size || fmt.Sprintf("%x", sha256.Sum256(raw)) != a.ID[33:] {
		return nil, errInvalid
	}
	mime, err := Inspect(raw)
	if err != nil || mime != a.MIME {
		return nil, errInvalid
	}
	return raw, nil
}

func (s *Store) Remove(a data.Attachment) {
	if !s.Owns(a) {
		return
	}
	root, err := s.root(false)
	if err != nil {
		return
	}
	defer root.Close()
	name := filepath.Base(a.Path)
	st, err := root.Lstat(name)
	if err == nil && st.Mode().IsRegular() {
		_ = root.Remove(name)
	}
}

// The check runs only on an actual output. No watcher or idle polling. Never
// evict files that may still be needed by a conversation, branch or draft.
func room(root *os.Root, added int) bool {
	dir, err := root.Open(".")
	if err != nil {
		return false
	}
	defer dir.Close()
	files, err := dir.ReadDir(4096)
	if (err != nil && !errors.Is(err, io.EOF)) || len(files) >= 4096 {
		return false
	}
	bytes := int64(added)
	for _, f := range files {
		st, err := root.Lstat(f.Name())
		if err != nil {
			return false
		}
		if st.Mode().IsRegular() {
			if st.Size() > 1<<30-bytes {
				return false
			}
			bytes += st.Size()
		}
	}
	return true
}

func (s *Store) save(raw []byte, mime string, index int) (*data.Attachment, error) {
	if s == nil {
		return nil, errUnsafe
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errUnsafe
	}
	root, err := s.root(true)
	if err != nil {
		return nil, errUnsafe
	}
	defer root.Close()
	if !room(root, len(raw)) {
		return nil, errQuota
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	id := fmt.Sprintf("%x-%x", nonce, sha256.Sum256(raw))
	kind, label := "image", "图片"
	if strings.HasPrefix(mime, "video/") {
		kind, label = "video", "视频"
	}
	a := &data.Attachment{ID: id, Kind: kind, Label: fmt.Sprintf("%s %d%s", label, index, extension(mime)), Size: int64(len(raw)), MIME: mime, Path: s.path(id, mime)}
	name := filepath.Base(a.Path)
	f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return nil, errUnsafe
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if errors.Join(err, f.Close()) != nil {
		_ = root.Remove(name)
		return nil, errors.New("无法写入媒体附件，请检查可用空间")
	}
	s.pending[a.Path] = *a
	return a, nil
}

// A history snapshot can be coalesced out, or the desktop may close before
// delivery. Never clean a newly written file based on an older snapshot.
func (s *Store) Published(refs map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for path := range s.pending {
		if refs[path] {
			delete(s.pending, path)
		}
	}
}

func (s *Store) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	for _, a := range pending {
		s.Remove(a)
	}
}

// Turn is a small, bounded admission gate. Raw bytes are consumed on the host
// callback, never retained by a UI callback, local snapshot or prompt history.
type Turn struct {
	Store         *Store
	Provider, Cwd string
	mu            sync.Mutex
	seen          map[string]bool
	total         int
	full          bool
}

func (t *Turn) Receive(m *agent.Media) (*data.Attachment, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.full || t.seen[m.ID] {
		return nil, ""
	}
	if len(t.seen) >= agent.MaxAttachments || m.ID == "" || len(m.ID) > 4096 {
		t.full = true
		return nil, "本轮媒体附件超过限制，已忽略后续附件"
	}
	if t.seen == nil {
		t.seen = make(map[string]bool)
	}
	t.seen[m.ID] = true
	if m.Error != "" {
		return nil, m.Error
	}
	raw := m.Data
	if m.Path != "" {
		if t.Provider != agent.Codex || m.Kind != "image" || len(raw) != 0 {
			return nil, errUnsafe.Error()
		}
		var err error
		raw, err = codexImage(t.Cwd, m)
		if err != nil {
			return nil, err.Error()
		}
	}
	if len(raw) > agent.MaxTurnOutputBytes-t.total {
		t.full = true
		return nil, "本轮媒体附件合计超过 48 MiB，已忽略后续附件"
	}
	t.total += len(raw)
	mime, err := Inspect(raw)
	if err != nil {
		return nil, err.Error()
	}
	if (m.MIME != "" && m.MIME != mime) || m.Kind != strings.SplitN(mime, "/", 2)[0] {
		return nil, errInvalid.Error()
	}
	if m.Path != "" {
		ext := strings.ToLower(filepath.Ext(m.Path))
		if ext != extension(mime) && !(mime == "image/jpeg" && ext == ".jpeg") {
			return nil, errInvalid.Error()
		}
	}
	a, err := t.Store.save(raw, mime, len(t.seen))
	if err != nil {
		return nil, err.Error()
	}
	return a, ""
}

// Inspect is also used when reopening the cache. Restrict raster headers and
// geometry to the same limits as the composer; video is never decoded by MYade.
func Inspect(raw []byte) (string, error) {
	if len(raw) > agent.MaxOutputVideoBytes {
		return "", errSize
	}
	mime, err := agent.RasterMIME(bytes.NewReader(raw))
	if err != nil {
		return "", errInvalid
	}
	if mime != "" {
		if len(raw) > agent.MaxOutputImageBytes {
			return "", errSize
		}
		return mime, nil
	}
	return videoType(raw)
}

// Discard releases an unpublished file from a cancelled history projection.
// Never remove a file already published in a durable conversation.
func (s *Store) Discard(a data.Attachment) {
	s.mu.Lock()
	_, pending := s.pending[a.Path]
	delete(s.pending, a.Path)
	s.mu.Unlock()
	if pending {
		s.Remove(a)
	}
}
