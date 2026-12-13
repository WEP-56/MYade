package myademcp

import (
	"context"
	"encoding/json"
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
	return context.WithValue(ctx, designBindingKey{}, id)
}

func DesignBinding(ctx context.Context) string {
	id, _ := ctx.Value(designBindingKey{}).(string)
	return id
}
