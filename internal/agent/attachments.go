package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/webp"
)

const (
	MaxAttachments    = 12
	MaxImageBytes     = 5 << 20
	MaxTurnImageBytes = 12 << 20
	maxImagePixels    = 24_000_000
)

// Attachment is a local file selected for this turn. Do not keep bytes in
// provider settings, the catalog, history or a subsequent steer.
type Attachment struct {
	Path          string
	Image         bool
	WorkspaceOnly bool // @ references must still be inside the turn workspace at send time.
}

type PromptImage struct {
	MIME   string `json:"mimeType"`
	Base64 string `json:"data"`
}

func (img PromptImage) dataURI() string { return "data:" + img.MIME + ";base64," + img.Base64 }

type ImageSession interface {
	SupportsImages() bool
	PromptWithImages(context.Context, string, Settings, []PromptImage, Sink) error
}

// RasterMIME sniffs image contents, not filename extensions. Unsupported
// formats like SVG can still be explicitly attached as local file references.
func RasterMIME(r io.Reader) (string, error) {
	cfg, format, err := image.DecodeConfig(io.LimitReader(r, 1<<20))
	if errors.Is(err, image.ErrFormat) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("图片头无法读取")
	}
	switch format {
	case "jpeg", "png", "gif", "webp":
	default:
		return "", nil
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxImagePixels/cfg.Height {
		return "", errors.New("图片超过 2400 万像素")
	}
	return "image/" + format, nil
}

func CheckLocalFile(path string) (os.FileInfo, error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") {
		return nil, errors.New("请选择本机文件")
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, errors.New("文件不存在或无法访问")
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("仅支持普通文件，不支持目录或符号链接")
	}
	return st, nil
}

// ResolveAttachments runs on the host worker, after negotiation with the
// provider. A path is always quoted as data, never interpolated into a command.
// Non-image files stay local: an agent reads them under its own permissions.
func ResolveAttachments(ctx context.Context, text string, files []Attachment, native bool) (string, []PromptImage, error) {
	if len(files) > MaxAttachments {
		return "", nil, errors.New("附件过多")
	}
	var refs []string
	var images []PromptImage
	var total int64
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		st, err := CheckLocalFile(file.Path)
		if err != nil {
			return "", nil, fmt.Errorf("附件 %q：%w", filepath.Base(file.Path), err)
		}
		if !file.Image || !native {
			refs = append(refs, fmt.Sprintf("- %q", file.Path))
			continue
		}
		if st.Size() > MaxImageBytes || total+st.Size() > MaxTurnImageBytes {
			return "", nil, errors.New("单张图片不能超过 5 MiB，合计不能超过 12 MiB")
		}
		raw, err := readImageFile(file.Path)
		if err != nil {
			return "", nil, fmt.Errorf("图片 %q：%w", filepath.Base(file.Path), err)
		}
		total += int64(len(raw))
		if total > MaxTurnImageBytes {
			return "", nil, errors.New("图片合计不能超过 12 MiB")
		}
		mime, err := RasterMIME(bytes.NewReader(raw))
		if err != nil || mime == "" {
			return "", nil, fmt.Errorf("图片 %q 已损坏或格式不支持", filepath.Base(file.Path))
		}
		images = append(images, PromptImage{MIME: mime, Base64: base64.StdEncoding.EncodeToString(raw)})
	}
	if len(refs) > 0 {
		text = strings.TrimSpace(text + "\n\n本地文件附件（路径仅作引用，请按当前权限读取，不能访问时请说明）：\n" + strings.Join(refs, "\n"))
	}
	if text == "" && len(images) > 0 {
		text = "请查看所附图片。"
	}
	return text, images, nil
}

func readImageFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxImageBytes+1))
	if len(b) > MaxImageBytes {
		return nil, errors.New("图片超过 5 MiB")
	}
	return b, err
}

// Pi RPC and ACP use the same image block shape.
func imageBlocks(images []PromptImage) []map[string]string {
	blocks := make([]map[string]string, 0, len(images))
	for _, img := range images {
		blocks = append(blocks, map[string]string{"type": "image", "mimeType": img.MIME, "data": img.Base64})
	}
	return blocks
}
