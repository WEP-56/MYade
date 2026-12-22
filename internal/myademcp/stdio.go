package myademcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"myade/internal/intelligentui"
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
		"_meta":       object{"anthropic/alwaysLoad": true, "antigravity/alwaysLoad": true},
		"name":        "ask_agent",
		"description": "Ask another local coding agent for one text-only second opinion in this workspace. Requires user confirmation, may consume model quota. No secrets, files, commands or background tasks.",
		"inputSchema": object{"type": "object", "additionalProperties": false, "required": []string{"agent", "task"},
			"properties": object{"agent": object{"type": "string", "enum": targets(parent)}, "task": object{"type": "string", "description": "A self-contained question (up to 4096 UTF-8 bytes)", "minLength": 1, "maxLength": 4096}}},
	}
}

// Keep reading JSON-RPC lines for cancellation, pings and EOF even
// while the user is reviewing a request.
func serve(in io.Reader, out io.Writer, parent string, ask Handler) error {
	return serveTools(in, out, parent, inventory{Ask: true}, ask, nil)
}

func serveTools(in io.Reader, out io.Writer, parent string, inv inventory, ask Handler, design DesignHandler) error {
	return serveToolsWithUI(in, out, parent, inv, ask, design, nil)
}

func serveToolsWithUI(in io.Reader, out io.Writer, parent string, inv inventory, ask Handler, design DesignHandler, render UIHandler) error {
	tools := make([]any, 0, 3+len(inv.Design))
	if inv.UI && render != nil {
		tools = append(tools, uiTools()...)
	}
	if inv.Ask {
		tools = append(tools, tool(parent))
	}
	for _, t := range inv.Design {
		tools = append(tools, object{"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema, "_meta": object{"anthropic/alwaysLoad": true, "antigravity/alwaysLoad": true}})
	}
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
				// MCP 2026-07-28 requires the result discriminator. Discovery
				// and tool lists also require cache hints: this inventory is
				// private to one desktop session and can change on rebind.
				body["resultType"] = "complete"
				if r.Method == "server/discover" || r.Method == "tools/list" {
					body["ttlMs"], body["cacheScope"] = 0, "private"
				}
			}
			write(r.ID, "result", body)
		}
		if r.Method == "initialize" {
			version := r.Params.ProtocolVersion
			if !slices.Contains(supported[1:], version) {
				version = supported[1]
			}
			legacy = true
			body := object{"protocolVersion": version, "serverInfo": info, "capabilities": caps}
			if inv.UI && render != nil {
				body["instructions"] = intelligentui.Instructions
			}
			result(body)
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
			body := object{"supportedVersions": supported, "capabilities": caps}
			if inv.UI && render != nil {
				body["instructions"] = intelligentui.Instructions
			}
			result(body)
		case "ping":
			result(object{})
		case "tools/list":
			result(object{"tools": tools})
		case "tools/call":
			var task Request
			var callUI json.RawMessage
			var callDesign DesignCall
			var valid bool
			if r.Params.Name == "get_ui_catalog" && inv.UI && render != nil {
				reply, err := uiCatalog(r.Params.Arguments)
				if err != nil {
					result(textResult(err.Error(), true))
				} else {
					result(textResult(reply, false))
				}
				continue
			} else if r.Params.Name == "render_ui" && inv.UI && render != nil {
				if _, err := intelligentui.Decode(r.Params.Arguments); err != nil {
					result(textResult(err.Error(), true))
					continue
				}
				callUI, valid = r.Params.Arguments, true
			} else if r.Params.Name == "ask_agent" && inv.Ask && ask != nil {
				var err error
				task, err = parse(r.Params.Arguments, parent)
				valid = err == nil
			} else if design != nil {
				callDesign, valid = inv.designCall(r.Params.Name, r.Params.Arguments)
			}
			if !valid {
				fail(-32602, "Invalid tool or arguments")
				continue
			}
			mu.Lock()
			if active != nil {
				mu.Unlock()
				fail(-32000, "A MYade tool call is already pending")
				continue
			}
			ctx, cancel := context.WithCancel(context.Background())
			active = &call{id: string(r.ID), cancel: cancel}
			mu.Unlock()
			wg.Go(func() {
				defer cancel()
				var body object
				if callUI != nil {
					reply, err := render(ctx, callUI)
					if err != nil {
						reply = err.Error()
					}
					body = textResult(reply, err != nil)
				} else if callDesign.Name != "" {
					raw, err := design(ctx, callDesign)
					if err != nil {
						body = textResult(err.Error(), true)
					} else if json.Unmarshal(raw, &body) != nil || body["content"] == nil {
						body = textResult("设计工具返回了无效结果", true)
					}
				} else {
					text, err := ask(ctx, task)
					if err != nil {
						text = err.Error()
					}
					body = textResult(text, err != nil)
				}
				mu.Lock()
				active = nil
				mu.Unlock()
				if ctx.Err() != nil {
					return
				}
				result(body)
			})
		default:
			fail(-32601, "Method not found")
		}
	}
	return scanner.Err()
}

func textResult(text string, failed bool) object {
	return object{"content": []object{{"type": "text", "text": text}}, "isError": failed}
}
