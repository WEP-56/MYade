package app

import (
	"errors"
	"testing"
)

// A failed preflight is a normal retryable turn, not a discarded draft.
func TestDesignPreflightRetry(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	picture := editPicture(t, v)
	const text = "请调整当前设计的首屏"
	first := v.send(t, text)
	first.finish(errors.New("设计工具尚未就绪，消息尚未发送。请在当前工作区打开设计面板后重试"))
	v.Frame()
	v.click(t, "重试本轮")
	if len(v.host.starts) != 2 {
		t.Fatal("retry did not start exactly once")
	}
	row := lastMessage(v.app.activeConversation())
	if row.Content != text || len(row.Attachments) != 1 || row.Attachments[0].Label != picture.Label || row.RetryOf == "" {
		t.Fatal("retry lost draft or attachment")
	}
	v.host.starts[1].finish(nil)
	v.Frame()
}
