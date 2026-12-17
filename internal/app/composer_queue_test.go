package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

func (v liveTestUI) queue(t *testing.T, text string) {
	t.Helper()
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type(text)
	v.Key(0, ui.KeyEnter)
	v.Frame()
	v.checkDisabled(t, false, "本轮结束后发", "撤回到输入框", "停止本轮")
	if v.app.draft.Peek() != "" || len(v.app.attachments) != 0 || len(v.host.responses) != 0 || len(v.host.cancels) != 0 {
		t.Fatal("queue entry steered, canceled or left a duplicate draft")
	}
}

// The host fixture drives readiness separately from provider identity. No
// provider gets an implicit steer or a replay after an unconfirmed one.
func TestQueueProviderSteer(t *testing.T) {
	for _, p := range agent.Providers() {
		t.Run(p.ID, func(t *testing.T) {
			v := newLiveTestUI(t, t.TempDir())
			v.app.draftAgent.Set(p.ID)
			run := v.send(t, "first")
			v.queue(t, "steer")
			v.checkDisabled(t, true, "立即插话")
			v.click(t, "本轮结束后发")
			run.sink(agent.Event{SteerReady: true})
			v.Frame()
			v.host.steerResult = make(chan error, 1)
			v.app.draft.Set("next draft")
			v.Frame()
			v.click(t, "立即插话")
			select {
			case got := <-v.host.responses:
				if got != [3]string{run.id, "steer", "steer"} {
					t.Fatal(got)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("no steer")
			}
			v.host.steerResult <- errors.New("not supported")
			for end := time.Now().Add(2 * time.Second); v.app.pendingPrompt() == nil && time.Now().Before(end); {
				v.Frame()
			}
			run.finish(nil)
			v.Frame()
			q := v.app.pendingPrompt()
			if run.provider != p.ID || len(v.host.starts) != 1 || len(v.host.cancels) != 0 || v.app.draft.Peek() != "next draft" || q == nil || q.Text != "steer" || q.after {
				t.Fatal("failed steer interrupted, replayed or overwrote the new draft")
			}
		})
	}
}

func TestQueueBackgroundContinuation(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	first := v.send(t, "原任务")
	path := filepath.Join(v.root, "notes.md")
	if err := os.WriteFile(path, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	if !a.addAttachment(data.Attachment{Kind: "reference", Path: path}) {
		t.Fatal("reference")
	}
	paste(t, v, transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, testPicture(t)))))
	first.sink(agent.Event{SteerReady: true})
	v.Frame()
	v.queue(t, "再验证一下")
	v.checkDisabled(t, false, "立即插话")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.cancels) != 0 || len(v.host.starts) != 1 {
		t.Fatal("empty enter caused stop or send")
	}
	v.click(t, "本轮结束后发")
	v.checkDisabled(t, false, "取消自动发送")
	v.capture(t, "queue-after")
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("再下一条草稿")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	other, err := a.importProject("别的项目", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.startNewSession(other.ID)
	a.draft.Set("别的工作区")
	v.Frame()
	first.finish(nil)
	first.finish(nil) // duplicated acknowledgements cannot send twice
	v.Frame()
	if len(v.host.starts) != 2 || len(v.host.responses) != 0 || a.draft.Peek() != "别的工作区" || a.activeConv.Peek() != "" {
		t.Fatal("continuation disturbed current composer or delivered more than once", v.Texts())
	}
	next := v.host.starts[1]
	files := next.request.Attachments
	if next.id != first.id || next.cwd != v.root || next.provider != first.provider || next.text != "再验证一下" || len(files) != 2 || !files[0].WorkspaceOnly || files[0].Path != path || !files[1].Image {
		t.Fatalf("wrong destination or content: %+v", next.request)
	}
	next.finish(nil)
	v.Frame()
	v.click(t, "会话：原任务")
	if a.draft.Peek() != "再下一条草稿" || a.pendingPrompt() != nil || len(a.activeConversation().Messages) != 2 || len(v.host.starts) != 2 {
		t.Fatal("lost or replayed draft")
	}
	a.sweepPictures()
	if _, err := os.Stat(files[1].Path); err != nil {
		t.Fatal(err)
	}
}

func TestQueuePaused(t *testing.T) {
	for _, tc := range []string{"unselected", "canceled", "stopped", "failed", "rejected"} {
		t.Run(tc, func(t *testing.T) {
			v := newLiveTestUI(t, t.TempDir())
			run := v.send(t, "任务")
			v.queue(t, "等我决定")
			v.checkDisabled(t, true, "立即插话")
			if tc != "unselected" {
				v.click(t, "本轮结束后发")
			}
			var err error
			wantStarts := 1
			switch tc {
			case "canceled":
				v.click(t, "取消自动发送")
			case "stopped":
				v.click(t, "停止本轮")
				err = context.Canceled
			case "failed":
				err = errors.New("failed")
			case "rejected":
				v.host.startErr = errors.New("rejected")
				wantStarts++
			}
			run.finish(err)
			v.Frame()
			v.visible(t, "立即插话", false)
			if q := v.app.pendingPrompt(); q == nil || q.after || len(v.host.starts) != wantStarts || len(v.host.responses) > 0 || len(v.app.activeConversation().Messages) != 1 {
				t.Fatal("lost queued message or sent without successful armed completion")
			}
			v.click(t, "撤回到输入框")
			if v.app.draft.Peek() != "等我决定" || v.app.pendingPrompt() != nil {
				t.Fatal("not restored")
			}
		})
	}
}

func TestQueueRestartAndWithdraw(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	run := v.send(t, "保存队列")
	paste(t, v, transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, testPicture(t)))))
	path := v.app.attachments[0].Path
	v.queue(t, "仅在原回合成功后发送")
	v.click(t, "本轮结束后发")
	v.app.draft.Set("另一个草稿")
	v.Frame()
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	run.finish(nil)
	v.Frame()
	b := newLiveTestUI(t, root)
	b.Frame()
	b.click(t, "会话：保存队列")
	q := b.app.pendingPrompt()
	if q == nil || q.after || q.turn != "" || len(q.Files) != 1 || !q.Files[0].Restored || b.app.draft.Peek() != "另一个草稿" || len(b.host.starts) != 0 || len(v.host.starts) != 1 {
		t.Fatal("restored consent or lost pending content")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	b.click(t, "撤回到输入框")
	if b.app.draft.Peek() != "仅在原回合成功后发送" || len(b.app.attachments) != 1 || b.app.attachments[0].Path != path || b.app.pendingPrompt().Text != "另一个草稿" {
		t.Fatal("swap overwrote draft")
	}
	b.click(t, "发送消息")
	if len(b.host.starts) != 1 || len(b.host.starts[0].request.Attachments) != 1 {
		t.Fatal("manual send")
	}
	b.host.starts[0].finish(nil)
	b.Frame()
	b.click(t, "撤回到输入框")
	if len(b.host.starts) != 1 || b.app.draft.Peek() != "另一个草稿" {
		t.Fatal("replayed parked draft")
	}
}

func TestQueueNarrowMissingFile(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "窄屏")
	path := filepath.Join(v.root, "notes.md")
	if err := os.WriteFile(path, []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	if !v.app.addAttachment(data.Attachment{Kind: "file", Path: path}) {
		t.Fatal("file")
	}
	v.Frame()
	v.click(t, "加入待发")
	v.Resize(960, 600)
	v.Frame()
	v.click(t, "展开右侧面板")
	v.Advance(300 * time.Millisecond)
	v.capture(t, "queue-narrow")
	v.click(t, "本轮结束后发")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	run.finish(nil)
	v.Frame()
	v.click(t, "撤回到输入框")
	if len(v.host.starts) != 1 || len(v.app.attachments) != 1 || v.app.attachments[0].Path != path {
		t.Fatal("dropped invalid attachment")
	}
}
