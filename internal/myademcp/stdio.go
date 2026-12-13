package myademcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"slices"
	"sync"
)

const modern = "2026-07-28"

var supported = []string{modern, "2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

type object = map[string]any
type rpcRequest struct {
	JSONRPC string
	ID      json.RawMessage
	Method  string
	Params  struct {
		Name, ProtocolVersion string
		Arguments, RequestID  json.RawMessage
		Meta                  struct {
			Version      string `json:"io.modelcontextprotocol/protocolVersion"`
			Capabilities object `json:"io.modelcontextprotocol/clientCapabilities"`
		} `json:"_meta"`
	}
}

func tool(parent string) object {
	return object{
		"name":        "ask_agent",
		"description": "Ask another local coding agent for one text-only second opinion in this workspace. Requires user confirmation, may consume model quota. No secrets, files, commands or background tasks.",
		"inputSchema": object{"type": "object", "additionalProperties": false, "required": []string{"agent", "task"},
			"properties": object{"agent": object{"type": "string", "enum": targets(parent)}, "task": object{"type": "string", "description": "A self-contained question (up to 4096 UTF-8 bytes)", "minLength": 1, "maxLength": 4096}}},
	}
}

// Keep reading JSON-RPC lines for cancellation, pings and EOF even
// while the user is reviewing a request.
func serve(in io.Reader, out io.Writer, parent string, ask Handler) error {
	info := object{"name": "MYade", "version": "1.0.0"}
	caps := object{"tools": object{}}
	var writes sync.Mutex
	enc := json.NewEncoder(out)
	write := func(id json.RawMessage, kind string, body object) {
		writes.Lock()
		defer writes.Unlock()
		_ = enc.Encode(object{"jsonrpc": "2.0", "id": id, kind: body})
	}
	type call struct {
		id     string
		cancel context.CancelFunc
	}
	var active *call
	var mu sync.Mutex
	var wg sync.WaitGroup
	defer func() {
		mu.Lock()
		if active != nil {
			active.cancel()
		}
		mu.Unlock()
		wg.Wait()
	}()
	legacy := false
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 256<<10)
	for scanner.Scan() {
		var r rpcRequest
		if json.Unmarshal(scanner.Bytes(), &r) != nil || r.JSONRPC != "2.0" || r.Method == "" {
			write(nil, "error", object{"code": -32600, "message": "Invalid request"})
			continue
		}
		if len(r.ID) == 0 {
			if r.Method == "notifications/cancelled" {
				mu.Lock()
				if active != nil && active.id == string(r.Params.RequestID) {
					active.cancel()
				}
				mu.Unlock()
			}
			continue
		}
		fail := func(code int, msg string) { write(r.ID, "error", object{"code": code, "message": msg}) }
		result := func(body object) {
			if r.Params.Meta.Version == modern {
				body["_meta"] = object{"io.modelcontextprotocol/serverInfo": info}
			}
			write(r.ID, "result", body)
		}
		if r.Method == "initialize" {
			version := r.Params.ProtocolVersion
			if !slices.Contains(supported[1:], version) {
				version = supported[1]
			}
			legacy = true
			result(object{"protocolVersion": version, "serverInfo": info, "capabilities": caps})
			continue
		}
		if version := r.Params.Meta.Version; version != "" && version != modern {
			write(r.ID, "error", object{"code": -32022, "message": "Unsupported protocol version", "data": object{"supported": supported, "requested": version}})
			continue
		} else if (!legacy || version != "") && (version == "" || r.Params.Meta.Capabilities == nil) {
			fail(-32602, "Missing protocol metadata")
			continue
		}
		switch r.Method {
		case "server/discover":
			result(object{"supportedVersions": supported, "capabilities": caps})
		case "ping":
			result(object{})
		case "tools/list":
			result(object{"tools": []object{tool(parent)}})
		case "tools/call":
			task, err := parse(r.Params.Arguments, parent)
			if r.Params.Name != "ask_agent" || err != nil {
				fail(-32602, "Invalid tool or arguments")
				continue
			}
			mu.Lock()
			if active != nil {
				mu.Unlock()
				fail(-32000, "A consultation is already pending")
				continue
			}
			ctx, cancel := context.WithCancel(context.Background())
			active = &call{id: string(r.ID), cancel: cancel}
			mu.Unlock()
			wg.Go(func() {
				defer cancel()
				text, err := ask(ctx, task)
				mu.Lock()
				active = nil
				mu.Unlock()
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					text = err.Error()
				}
				result(object{"content": []object{{"type": "text", "text": text}}, "isError": err != nil})
			})
		default:
			fail(-32601, "Method not found")
		}
	}
	return scanner.Err()
}
