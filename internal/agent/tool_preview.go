package agent

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

const toolPreviewLimit = 1500

var toolSecret = regexp.MustCompile(`(?i)password|passwd|secret|api[-_ ]?key|access[-_ ]?token|auth[-_ ]?token|authorization|bearer|cookie|private[-_ ]?key|credential|gh[pousr]_[A-Za-z0-9]|github_pat_|sk-[A-Za-z0-9]|AKIA[A-Z0-9]{16}|xox[baprs]-|[A-Za-z][A-Za-z0-9+.-]*://[^/[:space:]@]+:[^/[:space:]@]+@`)
var toolBlob = regexp.MustCompile(`[A-Za-z0-9+/_=-]{100,}`)

// ToolPreview projects inline, selectable desktop text without displaying
// commonly sensitive lines or opaque blobs. It does not fetch resources.
func ToolPreview(text string) string {
	var out strings.Builder
	n := 0
	for len(text) != 0 {
		line, rest, _ := strings.Cut(text, "\n")
		text = rest
		switch {
		case toolSecret.MatchString(line):
			line = "［敏感内容已隐藏］"
		case len(line) > 16384:
			line = "［过长内容已隐藏］"
		default:
			line = toolBlob.ReplaceAllString(line, "［不透明数据已隐藏］")
		}
		for _, r := range line {
			if unicode.IsControl(r) && r != '\t' || unicode.Is(unicode.Cf, r) {
				continue
			}
			if n == toolPreviewLimit {
				return strings.TrimSpace(out.String()) + "\n［预览已截断］"
			}
			out.WriteRune(r)
			n++
		}
		if text != "" {
			if n == toolPreviewLimit {
				return strings.TrimSpace(out.String()) + "\n［预览已截断］"
			}
			out.WriteByte('\n')
			n++
		}
	}
	return strings.TrimSpace(out.String())
}

func toolArgumentPreview(raw json.RawMessage) string {
	if len(raw) > 1024*1024 {
		return ""
	}
	var args map[string]json.RawMessage
	if json.Unmarshal(raw, &args) != nil {
		return ""
	}
	var result []string
	for _, key := range []string{"command", "path", "file_path", "filePath", "pattern", "query", "url", "description"} {
		var value string
		if json.Unmarshal(args[key], &value) == nil && value != "" {
			result = append(result, key+": "+value)
		}
	}
	return ToolPreview(strings.Join(result, "\n"))
}

func (o codexOutput) toolText(typ string) string {
	blocks := o.ContentItems
	if typ == "mcpToolCall" {
		if len(o.Result) > 1024*1024 {
			return ""
		}
		var r struct{ Content json.RawMessage }
		if json.Unmarshal(o.Result, &r) != nil {
			return ""
		}
		blocks = r.Content
	}
	if len(blocks) > 1024*1024 {
		return ""
	}
	var parts []struct{ Type, Text string }
	if json.Unmarshal(blocks, &parts) != nil {
		return ""
	}
	var out []string
	for _, p := range parts {
		if p.Type == "text" || p.Type == "inputText" {
			out = append(out, p.Text)
		}
	}
	return ToolPreview(strings.Join(out, "\n"))
}
