package app

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/phone"

	"github.com/egoist/mygo/ui"
)

type previewLink struct {
	v        phone.View
	canceled bool
}

func (f *previewLink) View() phone.View { return f.v }
func (f *previewLink) Begin(_ netip.Addr) error {
	f.v.Address = netip.MustParseAddr("192.168.1.24")
	f.v.Code = "ABcdEfghijkLmNop0123_xYz"
	f.v.Until = time.Now().Add(2 * time.Minute)
	return nil
}
func (f *previewLink) Cancel() { f.v.Code = ""; f.v.Pending = phone.Request{}; f.canceled = true }
func (f *previewLink) Decide(id string, approve, trust bool) error {
	if id == f.v.Pending.ID && approve {
		f.v.Devices = []phone.Device{{ID: "dev", Name: f.v.Pending.Name, Authorized: true, Online: true, Trusted: trust, Paired: time.Now()}}
	}
	f.v.Pending = phone.Request{}
	return nil
}
func (f *previewLink) Revoke(id string, remove bool) error {
	if f.v.Devices[0].ID == id {
		if remove {
			f.v.Devices = nil
		} else {
			d := &f.v.Devices[0]
			d.Trusted = false
			d.Authorized = false
			d.Online = false
		}
	}
	return nil
}
func (f *previewLink) Close() {}
func (f *previewLink) SetAccess(id string, access phone.Access) error {
	for i := range f.v.Devices {
		if f.v.Devices[i].ID == id {
			f.v.Devices[i].Access = access
		}
	}
	return nil
}

func TestPhoneDesktopUI(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	f := &previewLink{}
	p := v.app.phone
	p.link = f
	v.Resize(960, 600)
	click := func(label string) { t.Helper(); v.click(t, label); v.Advance(300 * time.Millisecond) }
	click("连接你的手机")
	if r, ok := v.Find("手机配对二维码"); !ok || r.W < 190 || r.H < 190 {
		t.Fatal("QR missing", r, v.Texts())
	}
	v.capture(t, "mobile-offer")
	v.Key(0, ui.KeyEscape)
	v.Advance(300 * time.Millisecond)
	if !f.canceled || p.open.Peek() {
		t.Fatal("dismiss did not cancel invitation")
	}
	click("连接你的手机")
	f.v.Code = ""
	f.v.Pending = phone.Request{ID: "one", Name: "Pixel 9", IP: "192.168.1.37", Check: "009321"}
	p.sync()
	v.Advance(300 * time.Millisecond)
	v.capture(t, "mobile-confirm")
	if control, ok := v.AccessByRole(ui.RoleCheckBox, "保持并记住连接"); !ok || control.Checked {
		t.Fatal("trust must default off")
	}
	click("保持并记住连接")
	click("允许连接")
	if len(f.v.Devices) != 1 || !f.v.Devices[0].Trusted {
		t.Fatal("trust mismatch")
	}
	click("管理已连接设备")
	v.Resize(1200, 820)
	v.Advance(300 * time.Millisecond)
	v.capture(t, "mobile-settings")
	click("发送消息：Pixel 9")
	if f.v.Devices[0].SendEnabled {
		t.Fatal("premature send grant")
	}
	click("取消设备操作")
	if f.v.Devices[0].SendEnabled {
		t.Fatal("canceled grant")
	}
	click("发送消息：Pixel 9")
	click("确认允许发送消息")
	if !f.v.Devices[0].SendEnabled || f.v.Devices[0].ResolveEnabled {
		t.Fatal("send grant mismatch")
	}
	click("审批与回答：Pixel 9")
	v.capture(t, "mobile-resolve-consent")
	click("确认允许审批与回答")
	if !f.v.Devices[0].ResolveEnabled {
		t.Fatal("missing resolve permission")
	}
	v.capture(t, "mobile-enabled")
	click("发送消息：Pixel 9")
	if f.v.Devices[0].SendEnabled || !f.v.Devices[0].ResolveEnabled {
		t.Fatal("permission separation")
	}
	click("撤销信任：Pixel 9")
	click("确认撤销信任")
	if f.v.Devices[0].Trusted {
		t.Fatal("device still trusted")
	}
	click("删除记录：Pixel 9")
	click("确认删除记录")
	if len(f.v.Devices) > 0 {
		t.Fatal("not deleted")
	}
	click("关闭设置")
	if _, ok := v.Find("连接你的手机"); !ok {
		t.Fatal("footer didn't reset")
	}
}

func TestMobileProjection(t *testing.T) {
	a := New()
	a.projects = []data.Project{{ID: "private-id", Name: "myade", Path: "private-path"}, {ID: "hidden", Hidden: true}}
	a.convs = []data.Conversation{
		boardThread("one", "private-id", agent.Codex, data.TurnDone),
		boardThread("two", "private-id", agent.Pi, data.TurnRunning),
		boardThread("three", "hidden", agent.Codex, data.TurnDone),
		boardThread("four", "private-id", agent.Codex, data.TurnDone),
	}
	a.convs[3].Archived = true
	a.convs[0].Messages[0].Turn.Entries = []data.TimelineEntry{{Kind: data.EntryCard, Text: "private-tool"}, {Kind: data.EntryText, Text: "回复"}}
	a.convs[0].Messages = append(a.convs[0].Messages, data.Message{Role: "user", Content: "private-unsent", Unsent: true})
	a.setEnabledAgents(map[string]bool{agent.Codex: true})
	r, ok := a.mobileRead("")
	index := r.(mobileIndex)
	if !ok || len(index.Chats) != 1 || len(index.Projects) != 1 || len(index.Agents) != 1 {
		t.Fatal(index)
	}
	if b, _ := json.Marshal(index); strings.Contains(string(b), "private-") || strings.Contains(string(b), "回复") {
		t.Fatal("extra data in index")
	}
	detail, ok := a.mobileRead(index.Chats[0].ID)
	messages := detail.(mobileDetail).Messages
	if !ok || len(messages) != 2 || messages[0].Role != "user" || messages[1].Text != "回复" {
		t.Fatal(messages)
	}
	a.convs[0].Archived = true
	if _, ok := a.mobileRead(index.Chats[0].ID); ok {
		t.Fatal("archived reads must fail")
	}
}
