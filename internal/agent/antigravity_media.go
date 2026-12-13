package agent

import (
	"crypto/sha256"
	"fmt"
)

// ACP v1 ContentBlock (also used by ToolCallContent). As in Kettu's
// contentRef, take image bytes or an explicitly typed embedded blob.
// URI, resource_link and arbitrary tool metadata are not file access grants.
type agyContent struct {
	Type, Text, MIMEType, Data string
	Resource                   *struct{ MIMEType, Blob string }
}

// The ordered RPC reader owns the batch. Snapshot the sink at prompt start
// so even a delayed decode cannot deliver to the next turn's sink.
type agyOutputs struct {
	batch mediaBatch
	emit  Sink
}

func (o *agyOutputs) media(block agyContent, toolID, messageID string, index int) {
	if o == nil || o.emit == nil || o.batch.full {
		return
	}
	var kind, mime, data string
	switch block.Type {
	case "image":
		if mediaKind(block.MIMEType) != "image" {
			return
		}
		kind, mime, data = "image", block.MIMEType, block.Data
	case "resource":
		r := block.Resource
		if r == nil || r.Blob == "" {
			return
		}
		kind, mime, data = mediaKind(r.MIMEType), r.MIMEType, r.Blob
	default:
		return
	}
	if kind == "" || data == "" {
		return
	}
	if toolID != "" {
		o.batch.emitToolMedia(o.emit, Antigravity+"-tool", toolID, index, kind, mime, data)
		return
	}
	// ACP messageId is optional and identifies the whole message, not
	// individual blocks. Distinguish multiple images without replaying one.
	if len(messageID) <= 4096 {
		key := fmt.Sprintf("%x:%x", sha256.Sum256([]byte(messageID)), sha256.Sum256([]byte(data)))
		o.batch.emitToolMedia(o.emit, Antigravity+"-message", key, 0, kind, mime, data)
	}
}
