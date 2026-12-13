package app

import (
	"bytes"
	"errors"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/workspace"
)

// Keep Files, chat previews and the full viewer on the same raster-only
// path. DecodeImage would also accept XML/SVG; do not use it for attachments.
func decodeMediaImage(raw []byte) (*ui.Bitmap, error) {
	return decodeMediaThumbnail(raw, 0)
}

func decodeMediaThumbnail(raw []byte, maxEdge int) (*ui.Bitmap, error) {
	if len(raw) > workspace.ImagePreviewLimit {
		return nil, errors.New("图片超过 16 MiB，已跳过预览")
	}
	// Also caps decoded pixels before the bitmap allocation.
	mime, err := agent.RasterMIME(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if mime == "" {
		return nil, errors.New("仅支持 PNG、JPEG、GIF 和 WebP 图片")
	}
	var b *ui.Bitmap
	if maxEdge > 0 {
		b, err = ui.DecodeBitmapScaled(raw, maxEdge)
	} else {
		b, err = ui.DecodeBitmap(raw)
	}
	if err != nil {
		return nil, errors.New("图片损坏或格式暂不支持")
	}
	return b, nil
}
