package myademcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// DesignTool is the JSON-serializable part of a Vetta tool registered by the
// desktop's trusted design renderer. Its handler stays in that renderer.
type DesignTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type designBindingKey struct{}

// WithDesignBinding pins calls to the renderer selection at turn start.
// The binding is local to MYade; it is never an MCP argument.
func WithDesignBinding(ctx context.Context, id string) context.Context {
	var binding atomic.Value
	binding.Store(id)
	return context.WithValue(ctx, designBindingKey{}, &binding)
}

func DesignBinding(ctx context.Context) string {
	if b, ok := ctx.Value(designBindingKey{}).(*atomic.Value); ok {
		return b.Load().(string)
	}
	return ""
}

// SetCreatedDesignBinding is a local receipt for a successful vetd_create.
// Only the host that selected the new document may advance the initiating
// call's binding. A renderer response or MCP argument cannot set it.
func SetCreatedDesignBinding(ctx context.Context, id string) {
	if b, ok := ctx.Value(designBindingKey{}).(*atomic.Value); ok && id != "" {
		b.Store(id)
	}
}

// Only upstream tools for which MYade has a desktop policy are exposed.
// In particular, do not forward vetd_install to a package manager.
func DesignTools(registered []DesignTool) []DesignTool {
	var tools []DesignTool
	seen := make(map[string]bool)
	for _, t := range registered {
		switch t.Name {
		case "vetd_status", "vetd_sizes", "vetd_screenshot", "vetd_history",
			"vetd_direction", "vetd_assets", "vetd_create", "vetd_export", "vetd_restore", "vetd_notes":
		default:
			continue
		}
		var schema struct{ Type string }
		if seen[t.Name] || t.Description == "" || json.Unmarshal(t.InputSchema, &schema) != nil || schema.Type != "object" {
			continue
		}
		seen[t.Name] = true
		t.InputSchema = slices.Clone(t.InputSchema)
		tools = append(tools, t)
	}
	slices.SortFunc(tools, func(a, b DesignTool) int { return strings.Compare(a.Name, b.Name) })
	return tools
}

type DesignCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type DesignHandler func(context.Context, DesignCall) (json.RawMessage, error)

type inventory struct {
	Ask    bool         `json:"ask"`
	UI     bool         `json:"ui,omitempty"`
	Design []DesignTool `json:"design"`
}

// Validate the top-level shape against the renderer's own tool schema.
// Forward the same canonical object the user sees in the approval.
// The Vetta handlers still own domain-specific parameter validation.
func (i inventory) designCall(name string, args json.RawMessage) (DesignCall, bool) {
	n := slices.IndexFunc(i.Design, func(t DesignTool) bool { return t.Name == name })
	if n < 0 || len(args) > 128<<10 || !utf8.Valid(args) {
		return DesignCall{}, false
	}
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	var schema struct {
		Properties map[string]struct{ Type string }
		Required   []string
	}
	var fields map[string]any
	if json.Unmarshal(i.Design[n].InputSchema, &schema) != nil || json.Unmarshal(args, &fields) != nil || fields == nil {
		return DesignCall{}, false
	}
	for _, k := range schema.Required {
		if fields[k] == nil {
			return DesignCall{}, false
		}
	}
	for k, value := range fields {
		property, ok := schema.Properties[k]
		if !ok || !matchesType(property.Type, value) {
			return DesignCall{}, false
		}
	}
	canonical, err := json.Marshal(fields)
	return DesignCall{Name: name, Arguments: canonical}, err == nil
}

func matchesType(kind string, value any) bool {
	switch value.(type) {
	case string:
		return kind == "string"
	case bool:
		return kind == "boolean"
	case float64:
		return kind == "number" || kind == "integer"
	case []any:
		return kind == "array"
	case map[string]any:
		return kind == "object"
	default:
		return false
	}
}
