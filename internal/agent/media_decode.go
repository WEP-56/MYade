package agent

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

// IDs cross into persistent history. Keep raw provider identifiers and
// potentially large server-controlled strings out of attachment keys.
func mediaID(source, itemID string, index int) string {
	sum := sha256.Sum256([]byte(itemID))
	return fmt.Sprintf("%s:%x:%d", source, sum[:16], index)
}

func mediaKind(mime string) string {
	if len(mime) > 64 {
		return ""
	}
	mime = strings.ToLower(mime)
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	}
	return ""
}

// inlineMedia only accepts strings from a provider's typed binary fields.
// Do not extract data from tool text, Markdown, URLs or arbitrary JSON. The
// store separately validates file signatures, dimensions and path ownership.
func inlineMedia(id, kind, mime, encoded string) *Media {
	m := &Media{ID: id, Kind: kind, Error: "媒体数据无效或格式暂不支持"}
	if len(mime) > 64 {
		return m
	}
	mime = strings.ToLower(mime)
	encoded = strings.TrimSpace(encoded)
	if len(encoded) >= 5 && strings.EqualFold(encoded[:5], "data:") {
		h, body, ok := strings.Cut(encoded[5:], ",")
		if !ok || len(h) > 80 {
			return m
		}
		declared, ok := strings.CutSuffix(strings.ToLower(h), ";base64")
		if !ok || declared == "" || (mime != "" && mime != declared) {
			return m
		}
		mime, encoded = declared, body
	}
	limit := MaxOutputImageBytes
	switch mime {
	case "", "image/jpeg", "image/png", "image/gif", "image/webp":
		if kind != "image" {
			return m
		}
	case "video/mp4", "video/webm":
		if kind != "video" {
			return m
		}
		limit = MaxOutputVideoBytes
	default:
		return m
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(limit) {
		m.Error = "媒体超出单个文件大小上限"
		return m
	}
	codec := base64.StdEncoding
	if len(encoded)%4 != 0 {
		codec = base64.RawStdEncoding
	}
	data, err := codec.Strict().DecodeString(encoded)
	if err != nil || len(data) == 0 {
		return m
	}
	if len(data) > limit {
		m.Error = "媒体超出单个文件大小上限"
		return m
	}
	m.MIME, m.Data, m.Error = mime, data, ""
	return m
}

// A batch belongs to one turn. A repeated completed event is not another
// output. Emit a single visible overflow instead of flooding the timeline.
type mediaBatch struct {
	seen  map[string]bool
	bytes int
	full  bool
}

func (b *mediaBatch) add(m *Media) bool {
	if m == nil || m.ID == "" || b.full || b.seen[m.ID] {
		return false
	}
	if len(b.seen) >= MaxAttachments || len(m.Data) > MaxOutputVideoBytes-b.bytes {
		b.full = true
		*m = Media{ID: m.ID, Kind: m.Kind, Error: "本轮媒体数量或数据量已达上限，已跳过其余输出"}
		return true
	}
	if b.seen == nil {
		b.seen = make(map[string]bool)
	}
	b.seen[m.ID] = true
	b.bytes += len(m.Data)
	return true
}
