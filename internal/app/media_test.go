package app

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myade/internal/agent"
	"myade/internal/data"
)

func TestOutputMediaLifecycle(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "画一个图标")
	picture := testPicture(t)
	result := &agent.Media{Kind: "image", ID: "provider-private-key", Data: picture}
	run.sink(agent.Event{Text: "图标如下"})
	run.sink(agent.Event{Media: result})
	run.sink(agent.Event{Media: result})
	run.sink(agent.Event{Media: &agent.Media{Kind: "image", ID: "bad", MIME: "image/gif", Data: picture}})
	run.sink(agent.Event{Text: "完成"})
	run.finish(nil)
	v.Frame()
	a := v.app
	m := lastMessage(a.activeConversation())
	entries := m.Turn.Entries
	if len(entries) != 4 || entries[0].Text != "图标如下" || entries[1].Kind != data.EntryMedia || entries[1].Media == nil || entries[2].Kind != data.EntryNotice || entries[3].Text != "完成" {
		t.Fatalf("unexpected media projection: %+v", entries)
	}
	att := *entries[1].Media
	if att.MIME != "image/png" || len(m.Attachments) != 0 || len(a.attachments) != 0 {
		t.Fatalf("unexpected output: %+v", att)
	}
	if prefix := historyPrefix(*a.activeConversation(), "pi", v.root); strings.Contains(prefix, att.Path) || strings.Contains(prefix, att.ID) {
		t.Fatal("replayed media reference")
	}
	a.post(func() { a.forkConversation(run.id, m.ID) })
	v.Frame()
	forkID := a.activeConversation().ID
	if forkID == run.id || lastMessage(a.activeConversation()).Turn.Entries[1].Media == entries[1].Media {
		t.Fatal("missing independent fork metadata")
	}
	a.post(func() { a.deleteConversation(run.id) })
	v.Frame()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(v.root, "sessions.json"))
	if err != nil || bytes.Contains(b, []byte(result.ID)) || bytes.Contains(b, []byte(base64.StdEncoding.EncodeToString(picture))) {
		t.Fatal("missing history or raw provider data leaked", err)
	}
	reopened := newLiveTestUI(t, v.root)
	r := reopened.app
	got := lastMessage(r.convByID(forkID)).Turn.Entries[1].Media
	if got == nil || *got != att {
		t.Fatal("output lost on restart")
	}
	raw, err := r.readCachedMedia(*got)
	if err != nil || !bytes.Equal(raw, picture) {
		t.Fatal("output file lost on restart", err)
	}
	r.post(func() { r.deleteConversation(forkID) })
	reopened.Frame()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(att.Path); !os.IsNotExist(err) {
		t.Fatal("unreferenced output remained", err)
	}
}

func TestOutputMediaDraftIsIndependent(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "原图")
	picture := testPicture(t)
	run.sink(agent.Event{Media: &agent.Media{Kind: "image", ID: "sample", Data: picture}})
	run.finish(nil)
	v.Frame()
	a := v.app
	att := *lastMessage(a.activeConversation()).Turn.Entries[0].Media
	var added bool
	a.post(func() { added = a.attachCachedImage(att) })
	v.Frame()
	if !added || len(a.attachments) != 1 || a.attachments[0].Path == att.Path || a.attachments[0].Kind != "image" {
		t.Fatal("not an independent draft")
	}
	draft := a.attachments[0]
	edit := v.send(t, "改为蓝色")
	if len(edit.request.Attachments) != 1 || !edit.request.Attachments[0].Image || edit.request.Attachments[0].Path != draft.Path {
		t.Fatal("send did not use normal image path")
	}
	edit.finish(nil)
	v.Frame()
	att.Path = draft.Path
	a.post(func() { added = a.attachCachedImage(att) })
	v.Frame()
	if _, err := a.cachedMediaFile(att); err == nil || added {
		t.Fatal("accepted foreign attachment")
	}
}
