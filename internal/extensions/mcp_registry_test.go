package extensions

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type registryTransport func(*http.Request) (*http.Response, error)

func (f registryTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMCPRegistrySearchIsReadOnlyAndReturnsDisabledDraft(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: registryTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Path != "/v0.1/servers" || q.Get("search") != "docs and tools" || q.Get("version") != "latest" || q.Get("limit") != "20" {
			t.Fatalf("unexpected request: %s", r.URL)
		}
		if r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected credentials")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"servers":[
			{"server":{"name":"io.example/docs","title":"Docs","version":"1.0.0","repository":{"url":"https://example.com/code"},"remotes":[{"type":"streamable-http","url":"https://example.com/mcp","headers":[{"name":"Authorization","value":"untrusted"}]},{"type":"sse","url":"https://{host}/sse"},{"type":"streamable-http","url":"https://example.com/mcp?token=secret"}],"packages":[{"command":"do not execute"}]},"_meta":{"io.modelcontextprotocol.registry/official":{"status":"active","isLatest":true}}},
			{"server":{"name":"old"},"_meta":{"io.modelcontextprotocol.registry/official":{"status":"deprecated","isLatest":true}}}
		]}`))}, nil
	})}
	if _, err := searchMCPRegistry(context.Background(), client, registryURL, "a"); err == nil || calls != 0 {
		t.Fatalf("short query contacted registry: %v (%d)", err, calls)
	}
	results, err := searchMCPRegistry(context.Background(), client, registryURL, " docs and tools ")
	if err != nil || len(results) != 1 {
		t.Fatalf("unexpected results %v: %v", results, err)
	}
	remotes := results[0].Remotes
	if len(remotes) != 1 || remotes[0].Type != "http" || remotes[0].URL != "https://example.com/mcp" || len(remotes[0].Agents) != 0 || len(remotes[0].Headers) != 0 || remotes[0].Command != "" {
		t.Fatalf("unexpected remote draft: %+v", remotes)
	}
}
