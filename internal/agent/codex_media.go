package agent

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Codex app-server v2 (rust-v0.177.3): result is a base64 string for
// imageGeneration, but a structured object for mcpToolCall. Keep these fields
// opaque until we've matched the active thread, turn and completed item.
type codexOutput struct {
	Result, ContentItems json.RawMessage
	SavedPath, FileID    string
	Failure              *struct{ Type string }
	Success              *bool
}

func (o codexOutput) outputs(batch *mediaBatch, threadID, typ, itemID, status string, emit Sink) {
	if batch.full || len(itemID) > 4096 {
		return
	}
	send := func(m *Media) {
		if batch.add(m) {
			emit(Event{Method: "item/completed", Media: m})
		}
	}
	switch typ {
	case "imageGeneration":
		id := mediaID("codex-image", itemID, 0)
		if !batch.seen[id] {
			send(o.generatedImage(id, threadID, status))
		}
	case "mcpToolCall", "dynamicToolCall":
		if status != "completed" || (o.Success != nil && !*o.Success) {
			return
		}
		content := o.ContentItems
		if typ == "mcpToolCall" {
			var r struct {
				Content json.RawMessage
				IsError bool
			}
			if json.Unmarshal(o.Result, &r) != nil || r.IsError {
				return
			}
			content = r.Content
		}
		// As in Paseo, preserve the tool activity and emit media separately.
		// Decode one block at a time: a JSON array of many tiny text blocks
		// must not allocate a slice of large tagged unions.
		d := json.NewDecoder(bytes.NewReader(content))
		if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
			return
		}
		for i := 0; !batch.full && d.More(); i++ {
			if i >= 4096 {
				send(&Media{ID: mediaID("codex-limit", itemID, i), Kind: "image", Error: "工具返回的内容块过多，已跳过其余输出"})
				return
			}
			var block codexOutputBlock
			if err := d.Decode(&block); err != nil {
				if _, ok := err.(*json.UnmarshalTypeError); ok {
					continue
				}
				return
			}
			if block.Type == "text" || block.Type == "inputText" {
				continue
			}
			id := mediaID("codex-"+typ, itemID, i)
			if !batch.seen[id] {
				send(block.media(id, typ))
			}
		}
	}
}

func (o codexOutput) generatedImage(id, threadID, status string) *Media {
	m := &Media{ID: id, Kind: "image"}
	if status != "completed" || o.Failure != nil {
		m.Error = "Codex 未成功生成图片"
		if o.Failure != nil && o.Failure.Type == "usageLimitExceeded" {
			m.Error = "Codex 图片生成用量已达上限"
		}
		return m
	}
	var encoded string
	if json.Unmarshal(o.Result, &encoded) == nil && encoded != "" {
		m = inlineMedia(id, "image", "", encoded)
		if m.Error == "" {
			return m
		}
	}
	// As in Kettu's replay path, savedPath is only a hint. Ownership is
	// checked by the store, including when an inline result is unusable.
	if o.SavedPath != "" && len(o.SavedPath) <= 32768 {
		return &Media{ID: id, Kind: "image", ThreadID: threadID, Path: o.SavedPath}
	}
	if o.FileID != "" {
		m.Error = "Codex 仅返回了文件标识，当前无法读取图片"
	} else if m.Error == "" {
		m.Error = "Codex 未返回可用的图片数据"
	}
	return m
}

type codexOutputBlock struct {
	Type, MIMEType, Data, ImageURL string
	Resource                       *struct{ MIMEType, Blob string }
}

func (b codexOutputBlock) media(id, typ string) *Media {
	if typ == "dynamicToolCall" {
		if b.Type != "inputImage" {
			return nil
		}
		if !strings.HasPrefix(b.ImageURL, "data:") {
			return &Media{ID: id, Kind: "image", Error: "工具未提供内嵌图片，不自动读取外部链接"}
		}
		return inlineMedia(id, "image", "", b.ImageURL)
	}
	switch b.Type {
	case "image":
		if b.MIMEType == "" {
			return &Media{ID: id, Kind: "image", Error: "工具没有声明图片格式"}
		}
		return inlineMedia(id, "image", b.MIMEType, b.Data)
	case "resource":
		if r := b.Resource; r != nil {
			if kind := mediaKind(r.MIMEType); kind != "" {
				return inlineMedia(id, kind, r.MIMEType, r.Blob)
			}
		}
	case "resource_link":
		if kind := mediaKind(b.MIMEType); kind != "" {
			return &Media{ID: id, Kind: kind, Error: "工具仅返回了资源链接，未自动下载"}
		}
	}
	return nil
}
