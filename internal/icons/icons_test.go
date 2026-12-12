package icons

import "testing"

func TestAllParse(t *testing.T) {
	all := map[string]any{}
	_ = all
	for name, svg := range map[string]interface{ Unsupported() []string }{
		"check": Check, "panel-left": PanelLeft, "radar": Radar, "settings": Settings,
		"minimize": Minimize, "maximize": Maximize, "restore": Restore, "close": Close,
		"emblem": Emblem, "claude": Agent(AgentClaude), "codex": Agent(AgentCodex),
		"pi": Agent(AgentPi), "opencode": Agent(AgentOpenCode), "kiro": Agent(AgentKiro),
		"gemini": Agent(AgentGemini), "custom": Agent(AgentCustom),
		"antigravity": Agent(AgentAntigravity),
	} {
		if u := svg.Unsupported(); len(u) > 0 {
			t.Errorf("%s unsupported: %v", name, u)
		}
	}
}
