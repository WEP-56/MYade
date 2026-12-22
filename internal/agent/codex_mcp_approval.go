package agent

import (
	"encoding/json"
	"strings"
)

// Codex represents MCP tool approvals as empty form elicitations. Support
// exactly human-reviewed confirmations. Never approve URL/auth/credential
// elicitations, arbitrary requested fields, or persistent grants.
func (s *codexSession) requestMCPApproval(m wire) {
	if len(m.ID) == 0 {
		return
	}
	deny := map[string]any{"action": "decline", "content": nil}
	var p struct {
		Mode, ServerName, Message string
		RequestedSchema           struct {
			Type       string
			Properties map[string]json.RawMessage
			Required   []string
		}
	}
	if s.consult || json.Unmarshal(m.Params, &p) != nil || p.Mode != "form" || p.ServerName == "" || p.RequestedSchema.Type != "object" || len(p.RequestedSchema.Required) > 0 || len(p.RequestedSchema.Properties) > 0 {
		_ = s.rpc.reply(m.ID, deny)
		return
	}
	detail := diagnostic(p.Message)
	if strings.TrimSpace(detail) == "" {
		_ = s.rpc.reply(m.ID, deny)
		return
	}
	opts := []Option{{ID: "allow", Label: "允许一次", Allow: true}, {ID: "decline", Label: "拒绝"}}
	responses := map[string]any{"allow": map[string]any{"action": "accept", "content": map[string]any{}}, "decline": deny}
	if !s.ask(m.ID, "Codex MCP · "+diagnostic(p.ServerName), detail, opts, responses) {
		_ = s.rpc.reply(m.ID, deny)
	}
}
