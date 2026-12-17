package app

import (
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

type fileSteerHost struct {
	*liveTestHost
	sent []agent.Attachment
}

func (h *fileSteerHost) PrepareSteerAttachments(id, text string, files []agent.Attachment) (func() error, bool) {
	h.sent = files
	return h.PrepareSteer(id, text), false
}
func TestSteerAttachmentUI(t *testing.T) {
	for _, scenario := range []string{"accepted", "rejected", "new-draft", "missing"} {
		t.Run(scenario, func(t *testing.T) {
			v := newLiveTestUI(t, t.TempDir())
			a := v.app
			host := &fileSteerHost{liveTestHost: v.host}
			a.host = host
			host.steerResult = make(chan error, 1)
			run := v.send(t, "first")
			run.sink(agent.Event{SteerReady: true})
			v.Frame()
			text := ""
			if scenario != "accepted" {
				path := filepath.Join(v.root, "ref.md")
				if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
					t.Fatal(err)
				}
				if !a.addAttachment(data.Attachment{Kind: "reference", Path: path}) {
					t.Fatal("reference failed")
				}
				text = "带文件"
			}
			paste(t, v, transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, testPicture(t)))))
			if err := v.Focus("会话内容"); err != nil {
				t.Fatal(err)
			}
			if text != "" {
				v.Type(text)
			}
			v.Key(0, ui.KeyEnter)
			v.Frame()
			v.checkDisabled(t, false, "立即插话")
			v.click(t, "本轮结束后发")
			q := a.pendingPrompt()
			image := q.Files[len(q.Files)-1]
			if scenario == "missing" {
				if err := os.Remove(image.Path); err != nil {
					t.Fatal(err)
				}
			}
			v.click(t, "立即插话")
			if scenario == "missing" {
				if a.pendingPrompt() == nil || a.pendingPrompt().after || len(host.sent) != 0 {
					t.Fatal("missing attachment was sent or replay armed")
				}
				run.finish(nil)
				v.Frame()
				if len(host.starts) != 1 {
					t.Fatal("auto sent stale files")
				}
				return
			}
			select {
			case x := <-host.responses:
				if x[0] != run.id || x[2] != text {
					t.Fatal(x)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("missing request")
			}
			if len(host.sent) != len(q.Files) || !host.sent[len(host.sent)-1].Image || len(host.sent) > 1 && !host.sent[0].WorkspaceOnly {
				t.Fatal(host.sent)
			}
			if len(a.preferencesSnapshot().Queued[run.id].Files) != len(q.Files) || a.pendingPrompt() != nil {
				t.Fatal("in-flight attachments lost or still actionable")
			}
			a.steerQueued(q)
			if scenario == "new-draft" {
				a.draft.Set("新的输入")
			}
			a.sweepPictures()
			if _, err := os.Stat(image.Path); err != nil {
				t.Fatal(err)
			}
			if scenario == "accepted" {
				host.steerResult <- nil
			} else {
				host.steerResult <- errors.New("rejected")
			}
			for end := time.Now().Add(3 * time.Second); a.runningTurn().SendingSteer != "" && time.Now().Before(end); {
				v.Frame()
			}
			entries := a.runningTurn().Entries
			e := entries[len(entries)-1]
			if e.Kind != data.EntrySteer || len(e.Attachments) != len(q.Files) || len(host.starts) != 1 || len(host.cancels) != 0 || len(host.responses) != 0 {
				t.Fatal(e)
			}
			switch scenario {
			case "accepted":
				if e.Request != data.RequestAnswered || a.queued[run.id] != nil || len(a.attachments) != 0 {
					t.Fatal("accepted files replayable")
				}
				if _, ok := v.Find("预览附件 " + image.Label); !ok {
					t.Fatal("no image-only bubble", v.Texts())
				}
			case "rejected":
				if e.Request != data.RequestExpired || a.draft.Peek() != text || len(a.attachments) != 2 || a.attachments[1].Path != image.Path {
					t.Fatal("rejected steer lost files")
				}
			case "new-draft":
				if a.draft.Peek() != "新的输入" || a.pendingPrompt() == nil || a.pendingPrompt().after || len(a.pendingPrompt().Files) != 2 {
					t.Fatal("replaced user's draft or armed replay")
				}
			}
			run.finish(nil)
			v.Frame()
			a.sweepPictures()
			if _, err := os.Stat(image.Path); err != nil || len(host.starts) != 1 {
				t.Fatal("lost attachment or fallback new turn", err)
			}
		})
	}
}
