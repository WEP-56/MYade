package myademcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const sampleUI = `{"spec":{"root":{"type":"heading","text":"UNIQUE_RENDER_PAYLOAD"}}}`

func TestIntelligentUIMCP(t *testing.T) {
	in, w := io.Pipe()
	out, r := io.Pipe()
	defer w.Close()
	defer out.Close()
	done := make(chan error, 1)
	go func() {
		done <- serveToolsWithUI(in, r, "pi", inventory{UI: true}, nil, nil, func(_ context.Context, raw json.RawMessage) (string, error) {
			if !strings.Contains(string(raw), "UNIQUE_RENDER_PAYLOAD") {
				return "", fmt.Errorf("missing payload")
			}
			return "OK: ui-test (revision 1), accepted", nil
		})
		r.Close()
	}()
	scanner := bufio.NewScanner(out)
	call := func(line string) string {
		t.Helper()
		if _, err := fmt.Fprintln(w, line); err != nil {
			t.Fatal(err)
		}
		if !scanner.Scan() {
			t.Fatal("missing reply")
		}
		return scanner.Text()
	}
	init := call(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)
	if !strings.Contains(init, "instructions") || !strings.Contains(init, "render_ui") {
		t.Fatal(init)
	}
	list := call(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if !strings.Contains(list, "render_ui") || !strings.Contains(list, "get_ui_catalog") || strings.Contains(list, "ask_agent") {
		t.Fatal(list)
	}
	rendered := call(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"render_ui","arguments":` + sampleUI + `}}`)
	if !strings.Contains(rendered, "OK: ui-test") || strings.Contains(rendered, "UNIQUE_RENDER_PAYLOAD") || len(rendered) > 512 {
		t.Fatal(rendered)
	}
	docs := call(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_ui_catalog","arguments":{"section":"interaction"}}}`)
	if !strings.Contains(docs, "slider") || strings.Contains(docs, "UNIQUE_RENDER_PAYLOAD") {
		t.Fatal(docs)
	}
	w.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("stdio did not close")
	}
}
func TestIntelligentUIAuthenticatedLink(t *testing.T) {
	link, err := NewWithUI("pi", nil, nil, nil, func(ctx context.Context, raw json.RawMessage) (string, error) {
		if string(raw) != sampleUI {
			t.Error(string(raw))
		}
		return "OK: ui-test", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer link.Close()
	port, key := link.Config.Env[envPort], link.Config.Env[envKey]
	for _, auth := range []bool{false, true} {
		r, err := http.NewRequest("POST", "http://127.0.0.1:"+port+"/ui", strings.NewReader(sampleUI))
		if err != nil {
			t.Fatal(err)
		}
		if auth {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if auth && (resp.StatusCode != 200 || string(b) != "OK: ui-test") {
			t.Fatalf("unexpected receipt %d %s", resp.StatusCode, b)
		}
		if !auth && resp.StatusCode != 404 {
			t.Fatal("unauthenticated")
		}
	}
}
