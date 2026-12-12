// Package workspace reads the selected local project independently of the UI.
package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Location struct {
	Path              string
	Line, Column, End int
}

var suffix = regexp.MustCompile(`(?::([0-9]+)(?::([0-9]+))?|#L([0-9]+)(?:-L?([0-9]+))?)$`)

func Resolve(root, dest string) (Location, error) {
	var l Location
	if m := suffix.FindStringSubmatch(dest); m != nil {
		l.Line, _ = strconv.Atoi(m[1] + m[3])
		l.Column, _ = strconv.Atoi(m[2])
		l.End, _ = strconv.Atoi(m[4])
		dest = strings.TrimSuffix(dest, m[0])
	}
	if strings.HasPrefix(strings.ToLower(dest), "file:") {
		u, err := url.Parse(dest)
		if err != nil || (u.Host != "" && u.Host != "localhost") || u.Path == "" {
			return l, errors.New("无法预览远程文件")
		}
		dest = u.Path
		if len(dest) > 3 && dest[0] == '/' && dest[2] == ':' {
			dest = dest[1:]
		}
	} else if decoded, err := url.PathUnescape(dest); err == nil {
		dest = decoded
	}
	dest = filepath.Clean(filepath.FromSlash(dest))
	if filepath.IsAbs(dest) {
		rel, err := filepath.Rel(root, dest)
		if err != nil {
			return l, errors.New("仅能预览当前项目内的文件")
		}
		dest = rel
	}
	if !filepath.IsLocal(dest) || dest == "." {
		return l, errors.New("仅能预览当前项目内的文件")
	}
	l.Path = filepath.ToSlash(dest)
	return l, nil
}

type Node struct {
	Path          string
	Dir, Expanded bool
	Depth         int
}
type Tree struct {
	Rows []Node
	Note string
}

func List(ctx context.Context, root string, expanded map[string]bool, query string) (*Tree, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	tree := &Tree{}
	query = strings.ToLower(strings.TrimSpace(query))
	var visit func(string, int) error
	visit = func(dir string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := fs.ReadDir(r.FS(), dir)
		if err != nil {
			if dir == "." {
				return err
			}
			tree.Note = "部分目录无法读取"
			return nil
		}
		slices.SortStableFunc(entries, func(a, b fs.DirEntry) int {
			if a.IsDir() == b.IsDir() {
				return 0
			}
			if a.IsDir() {
				return -1
			}
			return 1
		})
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if e.Name() == ".git" {
				continue
			}
			name := path.Join(dir, e.Name())
			if query != "" {
				if e.IsDir() {
					switch e.Name() {
					case "node_modules", ".cache", ".venv", "target":
						continue
					}
					if err := visit(name, depth+1); err != nil {
						return err
					}
				} else if strings.Contains(strings.ToLower(name), query) {
					tree.Rows = append(tree.Rows, Node{Path: name})
				}
				if len(tree.Rows) >= 500 {
					tree.Note = "仅显示前 500 个结果"
					return fs.SkipAll
				}
				continue
			}
			open := e.IsDir() && expanded[name]
			tree.Rows = append(tree.Rows, Node{name, e.IsDir(), open, depth})
			if open {
				if err := visit(name, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	err = visit(".", 0)
	if errors.Is(err, fs.SkipAll) {
		err = nil
	}
	return tree, err
}

const PreviewLimit = 2 << 20

type Document struct {
	Text, Encoding string
	Lines          int
}

func Read(root, name string) (*Document, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	info, err := r.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("仅支持普通文件")
	}
	f, err := r.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, PreviewLimit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > PreviewLimit {
		return nil, fmt.Errorf("文件超过 %d MiB，已跳过预览", PreviewLimit>>20)
	}
	if bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return nil, errors.New("二进制或非 UTF-8 文件，无法显示文本")
	}
	encoding := "UTF-8"
	if bytes.HasPrefix(b, []byte{0xef, 0xbb, 0xbf}) {
		encoding += " BOM"
		b = b[3:]
	}
	n := bytes.Count(b, []byte{'\n'})
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	if n == 0 {
		n = 1
	}
	return &Document{string(b), encoding, n}, nil
}
