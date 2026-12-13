package agent

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The 2.5 wire order is newest first. User steering, tool parts and
// intermediate assistant messages may all occur before one idle marker.
func TestOpenCodeHistoryReadOnly(t *testing.T) {
	for _, mode := range []string{"ok", "wrongID", "wrongDir", "child", "archived", "revert", "mutated", "foreignPage", "missing", "cycle", "moved"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			reads, pages := 0, 0
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Errorf("mutating method %s", r.Method)
					http.Error(w, "unexpected", 400)
					return
				}
				switch r.URL.Path {
				case "/session/ses_test":
					reads++
					row := map[string]any{"id": "ses_test", "location": map[string]string{"directory": root}}
					switch mode {
					case "wrongID":
						row["id"] = "foreign"
					case "wrongDir":
						row["location"] = map[string]string{"directory": root + "-other"}
					case "child":
						row["parentID"] = "parent"
					case "archived":
						row["time"] = map[string]int{"archived": 1}
					case "revert":
						row["revert"] = map[string]string{"messageID": "user"}
					case "mutated":
						row["time"] = map[string]int{"updated": reads}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"data": row})
				case "/session/ses_test/message":
					pages++
					q := r.URL.Query()
					if pages > 2 || q.Get("limit") != "25" {
						t.Error("page limit not respected")
					}
					if pages == 1 {
						if q.Get("order") != "desc" || q.Has("cursor") {
							t.Error("incorrect order")
						}
						fmt.Fprint(w, `{"cursor":{"next":"next+2"},"data":[
						 {"type":"user","id":"unfinished","text":"not ready"},
						 {"type":"idle","id":"end","outcome":"succeeded"},
						 {"type":"assistant","id":"last","content":[{"type":"text","text":"done"}]},
						 {"type":"user","id":"steer","text":"extra"},
						 {"type":"assistant","id":"first","content":[{"type":"reasoning","text":"private"},{"type":"text","text":"working"},{"type":"tool","id":"call","state":{"status":"completed","content":[{"type":"file","mime":"image/png","uri":"file:///private"},{"type":"text","text":"private"},{"type":"file","mime":"image/png","uri":"data:image/png;base64,`+fixtureImage+`"}]}}]}
						]}`)
						return
					}
					if q.Get("cursor") != "next+2" || q.Has("order") {
						t.Error("invalid cursor request")
					}
					if mode == "cycle" {
						fmt.Fprint(w, `{"cursor":{"next":"next+2"},"data":[{"type":"user","id":"cycle"}]}`)
						return
					}
					a := `{"type":"user","id":"anchor","text":"repeat"}`
					switch mode {
					case "foreignPage":
						a = `{"type":"user","id":"anchor","sessionID":"elsewhere"}`
					case "missing":
						a = `{"type":"user","id":"other","text":"repeat"}`
					case "moved":
						a = `{"type":"location-switched","id":"move"},{"type":"user","id":"anchor"}`
					}
					fmt.Fprint(w, `{"data":[
					 {"type":"assistant","id":"first","content":[{"type":"text","text":"duplicate"}]},
					 {"type":"system","id":"sys","text":"private"},
					 {"type":"user","id":"external","text":"repeat","time":{"created":123456}},
					 {"type":"idle","id":"boundary","outcome":"succeeded"},
					 {"type":"assistant","id":"local","content":[{"type":"text","text":"skipped"}]},`+a+`]}`)
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
				}
			}))
			defer h.Close()
			s := ocServer{client: h.Client(), base: h.URL}
			rows, err := s.readHistory(t.Context(), "ses_test", root, "anchor")
			if mode != "ok" {
				if err == nil || rows != nil {
					t.Fatalf("accepted invalid %s", mode)
				}
				return
			}
			if err != nil || len(rows) != 3 || rows[0].ID != "anchor" || rows[0].AssistantText != "" || rows[2].Status != "incomplete" {
				t.Fatalf("invalid tail: %d, %v", len(rows), err)
			}
			x := rows[1]
			if x.ID != "external" || x.StartedAt.UnixMilli() != 123456 || x.UserText != "repeat\nextra" || x.AssistantText != "working\n\ndone" || len(x.Media) != 1 || len(x.Media[0].Data) == 0 || x.Status != "completed" {
				t.Fatal("incorrect public turn")
			}
		})
	}
}

func TestOpenCodeHistoryBounds(t *testing.T) {
	var rows ocHistoryList[ocHistoryMessage]
	if json.Unmarshal([]byte("["+strings.Repeat("{},", 4096)+"{}]"), &rows) == nil {
		t.Fatal("unbounded page")
	}
	if _, err := ReadOpenCodeHistory(t.Context(), Config{Cwd: t.TempDir(), NativeID: "ses_test"}, ""); err == nil {
		t.Fatal("no anchor")
	}
}

func TestOpenCodePromptReceipt(t *testing.T) {
	for _, scenario := range []struct{ body, want string }{
		{`{"data":{"id":"m","sessionID":"s","type":"user"}}`, "m"},
		{`{"data":{"id":"m","sessionID":"other","type":"user"}}`, ""},
		{`{"data":{"id":"m","sessionID":"s","type":"assistant"}}`, ""},
		{"", ""},
	} {
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, scenario.body) }))
		s := ocSession{ocServer: &ocServer{client: h.Client(), base: h.URL}, id: "s"}
		id, err := s.submitOpenCode(t.Context(), "/session/s/prompt", map[string]string{"text": "ok"})
		h.Close()
		if err != nil || id != scenario.want {
			t.Fatalf("unexpected receipt %s: %v", id, err)
		}
	}
}
