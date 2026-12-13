package agent

import (
	"reflect"
	"strings"
	"testing"
)

func TestMCPTransportWireShapes(t *testing.T) {
	http := MCPServer{Name: "docs", Type: "http", URL: "https://example.org/mcp", Headers: map[string]string{"Authorization": "Bearer fixture"}}
	if err := http.validate(); err != nil {
		t.Fatal(err)
	}
	for label, pair := range map[string][2]any{
		"codex":    {codexMCPEntry(http), map[string]any{"url": http.URL, "http_headers": http.Headers}},
		"opencode": {openCodeMCPEntry(http, "unused"), map[string]any{"type": "remote", "url": http.URL, "headers": http.Headers, "enabled": true}},
		"acp":      {acpMCPEntry(http), map[string]any{"name": "docs", "type": "http", "url": http.URL, "headers": []map[string]string{{"name": "Authorization", "value": "Bearer fixture"}}}},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s wire payload got %#v, want %#v", label, pair[0], pair[1])
		}
	}
	m := MCPServer{Name: "local", Command: "example", Env: map[string]string{"USER_VAR": "x"}}
	if err := m.validate(); err != nil {
		t.Fatal(err)
	}
	if a := acpMCPEntry(m); a["type"] != nil || !reflect.DeepEqual(a["args"], []string{}) || !reflect.DeepEqual(a["env"], []map[string]string{{"name": "USER_VAR", "value": "x"}}) {
		t.Fatalf("legacy ACP stdio: %v", a)
	}
	if o := openCodeMCPEntry(m, "fixture"); !reflect.DeepEqual(o["command"], []string{"example"}) || o["cwd"] != "fixture" {
		t.Fatalf("OpenCode stdio: %v", o)
	}
	http.Type = "sse"
	if a := acpMCPEntry(http); a["type"] != "sse" {
		t.Fatalf("SSE degraded silently: %v", a)
	}
}

func TestMCPRejectsMixedAndUnusableConfigsWithoutLeakingConnection(t *testing.T) {
	for _, m := range []MCPServer{
		{Type: "grpc", URL: "https://example.org"},
		{Type: "stdio", Command: "example", URL: "https://example.org"},
		{Type: "http", URL: "file:///tmp/any"},
		{Type: "http", URL: "https://u:secret@example.org"},
		{Type: "http", URL: "https://example.org", Env: map[string]string{"SECRET": "secret"}},
		{Type: "stdio", Command: "example", Headers: map[string]string{"SECRET": "secret"}},
	} {
		if err := m.validate(); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("unexpected validation message: %v", err)
		}
	}
}

func TestOpenCodeKeepsOnlyBuiltinMCPOnNativeToolList(t *testing.T) {
	for _, name := range []string{"myade", "user-tool"} {
		cfg := openCodeMCPEntry(MCPServer{Name: name, Command: "fixture"}, "fixture")
		flag, exists := cfg["codemode"]
		if exists != (name == "myade") || (exists && flag != false) {
			t.Fatalf("%s: unexpected Code Mode override: %v", name, flag)
		}
	}
}
