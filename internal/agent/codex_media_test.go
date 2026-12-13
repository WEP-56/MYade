package agent

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const fixtureImage = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII="

// Inject complete app-server v2 notifications, not model prose or live calls.
func TestCodexGeneratedMedia(t *testing.T) {
	s := &codexSession{thread: "thread", turn: &codexTurn{id: "turn"}}
	s.rpc = newPeer(&process{in: &codexReplies{}}, "")
	var got []*Media
	var activity *Activity
	s.setSink(func(e Event) {
		if e.Activity != nil {
			activity = e.Activity
		}
		if e.Media != nil {
			if activity == nil || activity.Status == "inProgress" || e.Method != "item/completed" {
				t.Fatal("output must follow activity completion")
			}
			got = append(got, e.Media)
		}
		if b := string(raw(e)); strings.Contains(b, fixtureImage) || strings.Contains(b, "private") {
			t.Fatal("serialized event included payload or file reference")
		}
	})
	notify := func(method, thread, turn, item string) {
		t.Helper()
		var m wire
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"method":"item/%s","params":{"threadId":"%s","turnId":"%s","item":%s}}`, method, thread, turn, item)), &m); err != nil {
			t.Fatal(err)
		}
		s.handle(m)
	}
	done := func(item string) { notify("completed", "thread", "turn", item) }
	image := `{"type":"imageGeneration","id":"img1","status":"completed","result":"` + fixtureImage + `","savedPath":"C:\\private\\generated_images\\thread\\img1.png","revisedPrompt":"private","generationId":"gen","failure":null}`
	notify("started", "thread", "turn", `{"type":"imageGeneration","id":"img1","status":"inProgress","result":""}`)
	notify("completed", "other", "turn", image)
	notify("completed", "thread", "other", image)
	notify("completed", "thread", "", image)
	done(`{"type":"imageView","id":"view","path":"private.png"}`)
	if len(got) != 0 {
		t.Fatal("wrong context or imageView emitted an output")
	}
	done(image)
	if activity.Kind != "imageGeneration" || activity.Title != "生成图片" {
		t.Fatal("wrong generation activity")
	}
	done(image)
	done(`{"type":"imageGeneration","id":"img2","status":"completed","fileId":"private","savedPath":"C:\\private\\generated_images\\thread\\img2.png"}`)
	done(`{"type":"imageGeneration","id":"img3","status":"completed","fileId":"private"}`)
	done(`{"type":"imageGeneration","id":"img4","status":"completed","result":"private://bad"}`)
	done(`{"type":"imageGeneration","id":"img5","status":"failed","failure":{"type":"usageLimitExceeded","limitId":"image_gen","resetsAt":null},"result":"` + fixtureImage + `","savedPath":"private"}`)
	done(`{"type":"imageGeneration","id":"img6","status":"completed","result":""}`)
	if len(got) != 6 {
		t.Fatalf("got %d media outputs", len(got))
	}
	if got[0].Kind != "image" || got[0].Path != "" || base64.StdEncoding.EncodeToString(got[0].Data) != fixtureImage {
		t.Fatal("missing inline generation")
	}
	if got[1].ThreadID != "thread" || got[1].Path != `C:\private\generated_images\thread\img2.png` || len(got[1].Data) != 0 {
		t.Fatal("missing native path hint or wrong ownership")
	}
	for _, v := range got[2:] {
		if v.Error == "" || v.Data != nil || v.Path != "" {
			t.Fatal("missing reason or leaked failed output")
		}
	}
	if !strings.Contains(got[4].Error, "上限") {
		t.Fatal("quota failure lost")
	}
	s.turn = &codexTurn{id: "second"}
	notify("completed", "thread", "second", image)
	if len(got) != 7 || got[6].ID != got[0].ID {
		t.Fatal("dedupe escaped the turn")
	}
}

func TestCodexToolMedia(t *testing.T) {
	s := &codexSession{thread: "thread", turn: &codexTurn{id: "turn"}}
	var got []*Media
	s.setSink(func(e Event) {
		if e.Media != nil {
			got = append(got, e.Media)
		}
	})
	done := func(item string) {
		s.handle(wire{Method: "item/completed", Params: json.RawMessage(`{"threadId":"thread","turnId":"turn","item":` + item + `}`)})
	}
	mcp := `{"type":"mcpToolCall","id":"call","tool":"draw","status":"completed","result":{"content":[
		{"type":"text","text":"![ref](file:///tmp/secret.png)"},
		{"type":"image","mimeType":"image/png","data":"` + fixtureImage + `"},
		{"type":"resource","resource":{"mimeType":"video/mp4","uri":"file:///private","blob":"AAAB"}},
		{"type":"resource_link","mimeType":"video/webm","uri":"https://private"},
		{"type":"image","data":"AAAA","mimeType":"image/svg+xml"},
		{"type":"inputImage","imageUrl":"data:image/png;base64,AAAB"}
	],"structuredContent":{"type":"image","data":"AAAB","mimeType":"image/png"}}}`
	done(mcp)
	done(mcp)
	done(strings.ReplaceAll(strings.Replace(mcp, `"call"`, `"fail"`, 1), "completed", "failed"))
	done(`{"type":"dynamicToolCall","id":"dynamic","status":"completed","success":true,"contentItems":[
		{"type":"inputText","text":"data:image/png;base64,AAAB"},
		{"type":"inputImage","imageUrl":"data:image/png;base64,` + fixtureImage + `"},
		{"type":"inputImage","imageUrl":"https://private"},
		{"type":"inputImage","imageUrl":"data:video/webm;base64,AAAB"}
	]}`)
	done(`{"type":"dynamicToolCall","id":"failed","status":"completed","success":false,"contentItems":[{"type":"inputImage","imageUrl":"data:image/png;base64,AAAB"}]}`)
	if len(got) != 7 {
		t.Fatalf("got %d media outputs", len(got))
	}
	if got[0].MIME != "image/png" || !bytes.Equal(got[0].Data, got[4].Data) || len(got[0].Data) == 0 || got[0].ID == got[4].ID {
		t.Fatal("missing separate MCP and dynamic images")
	}
	if got[1].Kind != "video" || got[1].MIME != "video/mp4" || !bytes.Equal(got[1].Data, []byte{0, 0, 1}) {
		t.Fatal("missing embedded video blob")
	}
	for _, i := range []int{2, 3, 5, 6} {
		if got[i].Error == "" || got[i].Path != "" || got[i].Data != nil || strings.Contains(got[i].Error, "private") {
			t.Fatalf("bad error fallback at %d", i)
		}
	}
}

func TestMediaDecodeBounds(t *testing.T) {
	for _, payload := range []string{"", "data:image/png;base64,", "data:image/jpeg;base64,AAAB", "not base64!", "https://example.org/", "AB==", strings.Repeat("A", base64.StdEncoding.EncodedLen(MaxOutputImageBytes)+1)} {
		if m := inlineMedia("test", "image", "image/png", payload); m.Error == "" || m.Data != nil {
			t.Fatal("invalid media accepted")
		}
	}
	var b mediaBatch
	for i := 0; i < MaxAttachments; i++ {
		m := &Media{ID: mediaID("src", "item", i), Kind: "image", Data: []byte{1}}
		if !b.add(m) || b.add(m) || m.Error != "" {
			t.Fatal("incorrect media dedupe")
		}
	}
	overflow := &Media{ID: "extra", Kind: "image", Path: "private"}
	if !b.add(overflow) || overflow.Error == "" || overflow.Path != "" || b.add(&Media{ID: "again"}) {
		t.Fatal("invalid count bound")
	}
	b = mediaBatch{bytes: MaxTurnOutputBytes}
	overflow = &Media{ID: "extra", Kind: "video", Data: []byte{1}}
	if !b.add(overflow) || overflow.Error == "" || overflow.Data != nil {
		t.Fatal("invalid byte bound")
	}
}
