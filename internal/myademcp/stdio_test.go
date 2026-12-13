package myademcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestVersionsAndTools(t *testing.T) {
	var input, output bytes.Buffer
	for _, line := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"unknown"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"canvas","arguments":{"agent":"codex","task":"x"}}}`,
	} {
		fmt.Fprintln(&input, line)
	}
	if err := serve(&input, &output, "claude-code", nil); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&output)
	for i, contains := range []string{"supportedVersions", "-32022", "2025-06-18", "ask_agent", "-32602"} {
		var resp struct {
			ID            int
			Result, Error json.RawMessage
		}
		if err := dec.Decode(&resp); err != nil {
			t.Fatal(err)
		}
		v := string(resp.Result) + string(resp.Error)
		if resp.ID != i+1 || !strings.Contains(v, contains) || strings.Contains(v, "canvas") || strings.Contains(v, "claude-code") {
			t.Fatal(i, v)
		}
	}
}

func TestCallCancellation(t *testing.T) {
	in, write := io.Pipe()
	defer write.Close()
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- serve(in, io.Discard, "pi", func(ctx context.Context, r Request) (string, error) {
			close(ready)
			<-ctx.Done()
			return "", ctx.Err()
		})
	}()
	fmt.Fprintln(write, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)
	fmt.Fprintln(write, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ask_agent","arguments":{"agent":"codex","task":"test"}}}`)
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("call not started")
	}
	fmt.Fprintln(write, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":2}}`)
	write.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation not propagated")
	}
}

func TestLinkRestrictions(t *testing.T) {
	for _, bad := range []string{
		`{"agent":"codex","task":"x"}`,
		`{"agent":"pi","task":"x"}`,
		`{"agent":"claude-code","task":"x","cwd":"other"}`,
		`{"agent":"claude-code","task":"x","command":"other"}`,
		`{"agent":"claude-code","task":"/review"}`,
		`{"agent":"claude-code","task":"x\u202e"}`,
		`{"agent":"claude-code","task":"` + strings.Repeat("x", 4097) + `"}`,
	} {
		if _, err := parse([]byte(bad), "codex"); err == nil {
			t.Fatal("invalid task accepted")
		}
	}
	link, err := New("pi", func(context.Context, Request) (string, error) { t.Error("unauthorized call"); return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	defer link.Close()
	cfg := link.Config
	if len(cfg.Args) != 1 || cfg.Args[0] != Flag || cfg.Env[envKey] == "" {
		t.Fatal("invalid stdio invocation")
	}
	client := http.Client{Transport: &http.Transport{}, Timeout: time.Second}
	for _, origin := range []bool{false, true} {
		r, err := http.NewRequest("POST", "http://127.0.0.1:"+cfg.Env[envPort]+"/ask", strings.NewReader(`{"agent":"codex","task":"test"}`))
		if err != nil {
			t.Fatal(err)
		}
		if origin {
			r.Header.Set("Authorization", "Bearer "+cfg.Env[envKey])
			r.Header.Set("Origin", "http://example.invalid")
		}
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Fatal("unauthorized client accepted")
		}
	}
}
