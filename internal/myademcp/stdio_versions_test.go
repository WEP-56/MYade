package myademcp

import (
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"
)

func TestWireDiscoveryInventoryAndCallsAcrossVersions(t *testing.T) {
	for _, modernWire := range []bool{true, false} {
		name := "legacy"
		if modernWire {
			name = "modern"
		}
		t.Run(name, func(t *testing.T) {
			in, req := io.Pipe()
			reply, out := io.Pipe()
			done := make(chan error, 1)
			go func() {
				done <- serve(in, out, "pi", func(context.Context, Request) (string, error) { return "fixture", nil })
				out.Close()
			}()
			defer req.Close()
			defer reply.Close()
			timer := time.AfterFunc(3*time.Second, func() { reply.Close(); req.Close() })
			defer timer.Stop()
			enc, dec := json.NewEncoder(req), json.NewDecoder(reply)
			send := func(id int, method string, params object, cache, failure bool) object {
				t.Helper()
				if params == nil {
					params = object{}
				}
				if modernWire {
					params["_meta"] = object{"io.modelcontextprotocol/protocolVersion": modern, "io.modelcontextprotocol/clientCapabilities": object{}}
				}
				if err := enc.Encode(object{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
					t.Fatal(err)
				}
				var r struct {
					ID            int
					Result, Error object
				}
				if err := dec.Decode(&r); err != nil || r.ID != id {
					t.Fatalf("invalid response: %+v (%v)", r, err)
				}
				if failure {
					if r.Result != nil || r.Error["code"] != float64(-32602) {
						t.Fatalf("wrong error: %+v", r)
					}
					return nil
				}
				if r.Error != nil || r.Result == nil {
					t.Fatalf("result missing: %+v", r)
				}
				if modernWire {
					if r.Result["resultType"] != "complete" || r.Result["_meta"] == nil {
						t.Fatalf("incomplete response: %v", r.Result)
					}
				} else if r.Result["resultType"] != nil || r.Result["_meta"] != nil {
					t.Fatalf("changed legacy wire: %v", r.Result)
				}
				if cache {
					if r.Result["ttlMs"] != float64(0) || r.Result["cacheScope"] != "private" {
						t.Fatalf("wrong cache policy: %v", r.Result)
					}
				} else if r.Result["ttlMs"] != nil || r.Result["cacheScope"] != nil {
					t.Fatalf("unexpected cache hints: %v", r.Result)
				}
				return r.Result
			}
			if modernWire {
				if send(1, "server/discover", nil, true, false)["supportedVersions"] == nil {
					t.Fatal("discovery omitted versions")
				}
			} else if send(1, "initialize", object{"protocolVersion": "2025-11-25"}, false, false)["protocolVersion"] != "2025-11-25" {
				t.Fatal("legacy version mismatch")
			}
			if send(2, "tools/list", nil, modernWire, false)["tools"] == nil {
				t.Fatal("missing inventory")
			}
			send(3, "ping", nil, false, false)
			send(4, "tools/call", object{"name": "unknown"}, false, true)
			if send(5, "tools/call", object{"name": "ask_agent", "arguments": object{"agent": "codex", "task": "fixture"}}, false, false)["content"] == nil {
				t.Fatal("missing content")
			}
			req.Close()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}
