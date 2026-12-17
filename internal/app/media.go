package app

import (
	"path/filepath"

	"myade/internal/agent"
	"myade/internal/data"
)

func (a *App) readCachedMedia(att data.Attachment) ([]byte, error) {
	return a.media.Read(att)
}

func (a *App) cachedMediaFile(att data.Attachment) (string, error) {
	if _, err := a.readCachedMedia(att); err != nil {
		return "", err
	}
	return att.Path, nil
}

// Run on the local history writer only, after an atomic save has succeeded.
// No filesystem scan; never collect a path merely because it looks like a
// generated file. Only a prior output entry confers ownership.
func (l *localStore) collectMedia(snapshot *localSnapshot) {
	keep := make(map[string]bool)
	for _, path := range snapshot.draftPaths {
		keep[path] = true
	}
	for _, c := range snapshot.Conversations {
		for _, m := range c.Messages {
			for _, a := range m.Attachments {
				keep[a.Path] = true
			}
			if m.Turn == nil {
				continue
			}
			for _, entry := range m.Turn.Entries {
				for _, att := range entry.Attachments {
					keep[att.Path] = true
				}
				a := entry.Media
				if entry.Kind == data.EntryMedia && a != nil && l.media.Owns(*a) {
					l.generated[a.Path] = *a
					keep[a.Path] = true
				}
			}
		}
	}
	l.media.Published(keep)
	for path, a := range l.generated {
		if !keep[path] {
			l.media.Remove(a)
			delete(l.generated, path)
		}
	}
}

// Called only on an explicit send from the viewer. Reuse the normal clipboard
// draft path, with identical capability/permission checks and byte budgets.
// An independent draft is safe if the source turn is deleted while queued.
func (a *App) attachCachedImage(att data.Attachment) bool {
	if att.Kind != "image" || att.Size > agent.MaxImageBytes {
		a.pushToast("单张图片不能超过 5 MiB", "warn")
		return false
	}
	before := len(a.attachments)
	raw, err := a.readCachedMedia(att)
	if err == nil {
		err = a.attachBitmap(raw)
	}
	if err != nil {
		a.pushToast("未添加图片："+err.Error(), "warn")
		return false
	}
	if len(a.attachments) != before+1 {
		return false
	} // The draft reported its own rejection.
	// Do not inherit a label from editable on-disk history.
	a.attachments[len(a.attachments)-1].Label = "查看中的图片" + filepath.Ext(att.Path)
	return true
}
