package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestCodexThreadDesignInventory(t *testing.T) {
	const ok = `{"data":[{"name":"myade","runtimeStatus":"connected","toolsError":null,"tools":{"vetd_status":{"name":"vetd_status"},"vetd_sizes":{"name":"vetd_sizes"}}}]}`
	for _, tc := range []struct {
		name              string
		responses         []string
		success, starting bool
	}{
		{"connected", []string{ok}, true, false},
		{"older server", []string{"unsupported", `{"data":[{"name":"external"}],"nextCursor":"b"}`, ok}, true, false},
		{"absent", []string{`{"data":[]}`}, false, false},
		{"starting", []string{`{"data":[{"name":"myade","runtimeStatus":"starting"}]}`}, false, true},
		{"broken", []string{`{"data":[{"name":"myade","runtimeStatus":"failed","toolsError":"private"}]}`}, false, false},
		{"partial", []string{`{"data":[{"name":"myade","tools":{"vetd_status":{"name":"vetd_status"}}}]}`}, false, false},
		{"loop", []string{`{"data":[],"nextCursor":"b"}`, `{"data":[],"nextCursor":"b"}`}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			starting, err := checkDesignInventory(t.Context(), "t", []string{"vetd_status", "vetd_sizes"}, func(_ context.Context, method string, params, out any) error {
				args := params.(map[string]string)
				if method != "mcpServerStatus/list" || args["threadId"] != "t" || n >= len(tc.responses) {
					t.Fatal(method, args, n)
				}
				if n == 0 && (args["serverName"] != "myade" || args["detail"] != "toolsAndAuthOnly") {
					t.Fatal("must request scoped inventory")
				}
				if n == 2 && args["cursor"] != "b" {
					t.Fatal("missing cursor")
				}
				payload := tc.responses[n]
				n++
				if payload == "unsupported" {
					return &rpcError{Code: -32602, Message: "private"}
				}
				return json.Unmarshal([]byte(payload), out)
			})
			if n != len(tc.responses) || starting != tc.starting || (err == nil) != tc.success || err != nil && !errors.Is(err, errDesignInventory) {
				t.Fatal(n, starting, err)
			}
		})
	}
}
