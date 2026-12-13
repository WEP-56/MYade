package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/workspace"
)

var attachmentFormats = []transfer.Format{transfer.FileList, transfer.URIList, transfer.PNG, "image/jpeg", "image/webp", "image/gif"}

func (a *App) attachmentTarget(el ui.Element, t design.Tokens) ui.Element {
	over := ui.NewSignal(false)
	return el.OnFileDragOver(over.Set).OnFileDrop(a.attachPaths).
		OnDataDragOver(func(_ transfer.Offer, on bool) { over.Set(on) }).
		OnDataDrop(transfer.DropOptions{Formats: attachmentFormats, Operations: transfer.Copy}, func(d transfer.Drop) {
			if !a.takeAttachments(d.Data) {
				a.pushToast("请拖入本机文件或图片，不支持网络链接", "neutral")
			}
		}).Style(s.BorderWidth(1), s.BorderColor(func() s.Color {
		if over.Get() {
			return t.Accent
		}
		return s.Transparent
	}))
}

func (a *App) pasteAttachments(text string) bool {
	// Spreadsheets and formatted selections often advertise an image as well.
	// Keep native text editing (including selection and undo) for those pastes.
	cb := ui.Current().Clipboard()
	formats := cb.Formats()
	if strings.ContainsAny(text, "\t\r\n") && !slices.Contains(formats, transfer.FileList) {
		return false
	}
	if _, ok := transfer.PreferredFormat(formats, attachmentFormats...); !ok {
		return false
	}
	return a.takeAttachments(cb.Data(attachmentFormats...))
}

func (a *App) takeAttachments(d transfer.Data) bool {
	handled := false
	for _, item := range d.Items() {
		if len(a.attachments) >= agent.MaxAttachments {
			a.pushToast("每条消息最多 12 个附件", "warn")
			return true
		}
		one := transfer.New(item)
		// Files and bitmap are alternate representations, not two attachments.
		if paths, err := one.Files(); err == nil && len(paths) > 0 {
			a.attachPaths(paths)
			handled = true
			continue
		}
		if format, ok := one.Preferred(attachmentFormats[2:]...); ok {
			handled = true
			b, err := item.Read(format)
			if err == nil {
				err = a.attachBitmap(b)
			}
			if err != nil {
				a.pushToast("未添加图片："+err.Error(), "warn")
			}
		}
	}
	return handled
}

func (a *App) attachPaths(paths []string) {
	for _, path := range paths {
		if len(a.attachments) >= agent.MaxAttachments {
			a.pushToast("每条消息最多 12 个附件", "warn")
			break
		}
		a.addAttachment(data.Attachment{Kind: "file", Path: path})
	}
}

func (a *App) attachBitmap(raw []byte) error {
	if len(a.attachments) >= agent.MaxAttachments {
		return errors.New("每条消息最多 12 个附件")
	}
	if len(raw) > agent.MaxImageBytes {
		return errors.New("单张图片不能超过 5 MiB")
	}
	mime, err := agent.RasterMIME(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if mime == "" {
		return errors.New("不支持的图片格式")
	}
	dir := ""
	if a.local != nil {
		dir = filepath.Join(filepath.Dir(a.local.path), "attachments")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(dir, "myade-paste-*."+strings.TrimPrefix(mime, "image/"))
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	cerr := f.Close()
	if err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	path := f.Name()
	if a.ownedPictures == nil {
		a.ownedPictures = make(map[string]bool)
	}
	a.ownedPictures[path] = true
	if !a.addAttachment(data.Attachment{Kind: "file", Path: path, Label: a.nextPictureLabel()}) {
		a.sweepPictures()
	}
	return nil
}

// Like Kettu, number pasted images within the draft. Never renumber a
// surviving image: a user may already refer to its label in the prompt.
func (a *App) nextPictureLabel() string {
	const prefix = "粘贴图片 "
	next := 1
	for _, att := range a.attachments {
		if number, ok := strings.CutPrefix(att.Label, prefix); ok {
			if n, err := strconv.Atoi(number); err == nil && n >= next {
				next = n + 1
			}
		}
	}
	return prefix + strconv.Itoa(next)
}

func (a *App) inspectAttachment(att *data.Attachment) error {
	path := filepath.Clean(att.Path)
	var st os.FileInfo
	var err error
	if att.Kind == "reference" {
		st, err = workspace.ReferenceInfo(a.projectRoot(), path)
	} else {
		st, err = agent.CheckLocalFile(path)
	}
	if err != nil {
		return err
	}
	att.Path, att.ID = path, "file:"+path
	if att.Label == "" {
		att.Label = filepath.Base(path)
	}
	if runtime.GOOS == "windows" {
		att.ID = strings.ToLower(att.ID)
	}
	att.Size = st.Size()
	if att.Kind == "reference" {
		return nil // @ only supplies a path. Do not inspect file contents, even images.
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	mime, err := agent.RasterMIME(f)
	if err != nil {
		return err
	}
	if mime == "" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp":
			return errors.New("图片无法识别")
		}
		att.Kind = "file"
		return nil
	}
	if st.Size() > agent.MaxImageBytes {
		return errors.New("单张图片不能超过 5 MiB")
	}
	att.Kind = "image"
	total := st.Size()
	for _, prev := range a.attachments {
		if prev.Kind == "image" && prev.ID != att.ID {
			total += prev.Size
		}
	}
	if total > agent.MaxTurnImageBytes {
		return errors.New("图片合计不能超过 12 MiB")
	}
	return nil
}

func (a *App) addAttachment(att data.Attachment) bool {
	if c := a.activeConversation(); c != nil && c.Archived {
		a.pushToast("恢复会话后才能添加附件", "neutral")
		return false
	}
	if att.Kind == "file" || att.Kind == "reference" {
		if err := a.inspectAttachment(&att); err != nil {
			a.pushToast(filepath.Base(att.Path)+"："+err.Error(), "warn")
			return false
		}
	}
	if slices.ContainsFunc(a.attachments, func(x data.Attachment) bool { return x.ID == att.ID }) {
		a.pushToast("附件已在草稿中", "neutral")
		return false
	}
	if len(a.attachments) >= agent.MaxAttachments {
		a.pushToast("每条消息最多 12 个附件", "warn")
		return false
	}
	a.attachments = append(a.attachments, att)
	a.bump(a.attachRev)
	a.composerInput.Focus()
	return true
}

func (a *App) removeAttachment(id string) {
	a.attachments = slices.DeleteFunc(a.attachments, func(x data.Attachment) bool { return x.ID == id })
	a.bump(a.attachRev)
	a.composerInput.Focus()
	a.sweepPictures()
}

// Do not silently send a previous workspace's file when changing the
// project of a new conversation. A draft without a project can go to the first.
func (a *App) chooseAttachmentProject(id string) {
	prev := a.draftProject.Peek()
	if prev == "" && id != "" && a.activeConv.Peek() == "" && a.host != nil && a.workspaceOpen.Peek() && !a.libraryOpen() && a.panelProject().activeTab.Peek() == "design" {
		defer a.openWorkspaceTab("design")
	}
	if prev == id || a.activeConv.Peek() != "" {
		// Removing an inactive workspace must not park the active chat's draft.
		a.draftProject.Set(id)
		return
	}
	next := "new:" + id
	if prev == "" && (a.draft.Peek() != "" || len(a.attachments) > 0) && a.drafts[next] == "" && len(a.attachmentDrafts[next]) == 0 {
		a.draftProject.Set(id)
		return
	}
	a.parkComposer()
	a.draftProject.Set(id)
	a.restoreComposer()
}

func (a *App) stashAttachmentDraft(id string) {
	if len(a.attachments) > 0 {
		if a.attachmentDrafts == nil {
			a.attachmentDrafts = map[string][]data.Attachment{}
		}
		a.attachmentDrafts[id] = slices.Clone(a.attachments)
	} else {
		delete(a.attachmentDrafts, id)
	}
}
func (a *App) restoreAttachmentDraft(id string) {
	a.attachments = a.attachmentDrafts[id]
	delete(a.attachmentDrafts, id)
	a.bump(a.attachRev)
}
func (a *App) forgetAttachmentDraft(id string) {
	delete(a.attachmentDrafts, id)
	a.sweepPictures()
}

// Keep a managed clipboard picture as long as a message (including retry)
// or a current or parked draft still refers to it.
func (a *App) sweepPictures() {
	if len(a.ownedPictures) == 0 {
		return
	}
	inUse := map[string]bool{}
	mark := func(files []data.Attachment) {
		for _, file := range files {
			if a.ownedPictures[file.Path] {
				inUse[file.Path] = true
			}
		}
	}
	if !a.closed {
		mark(a.attachments)
		for _, edit := range a.edits {
			mark(edit.files)
		}
		for _, draft := range a.attachmentDrafts {
			mark(draft)
		}
	}
	if a.closed && a.local != nil && a.local.preferences != "" {
		for _, draft := range a.savedDrafts() {
			mark(draft.Files)
		}
	}
	if !a.closed || a.local != nil {
		for _, q := range a.queued {
			mark(q.Files)
		}
		for _, edit := range a.edits {
			for _, m := range edit.tail {
				mark(m.Attachments)
			}
		}
		for _, c := range a.convs {
			for _, m := range c.Messages {
				mark(m.Attachments)
			}
		}
	}
	for path := range a.ownedPictures {
		if !inUse[path] {
			if err := a.removePicture(path); err == nil || os.IsNotExist(err) {
				delete(a.ownedPictures, path)
			}
		}
	}
}

func (a *App) prepareAttachments(root string, files []data.Attachment) ([]agent.Attachment, bool) {
	var out []agent.Attachment
	for _, att := range files {
		if att.Kind == "reference" {
			if _, err := workspace.ReferenceInfo(root, att.Path); err != nil {
				a.pushToast(att.Label+"："+err.Error(), "warn")
				return nil, false
			}
			out = append(out, agent.Attachment{Path: att.Path, WorkspaceOnly: true})
			continue
		}
		if att.Kind != "image" && att.Kind != "file" {
			a.pushToast("此附件暂不支持发送："+att.Label, "warn")
			return nil, false
		}
		if _, err := agent.CheckLocalFile(att.Path); err != nil {
			a.pushToast(att.Label+"："+err.Error(), "warn")
			return nil, false
		}
		out = append(out, agent.Attachment{Path: att.Path, Image: att.Kind == "image"})
	}
	return out, true
}

// Serialize image decoding so a multi-file drop cannot fan out into
// twelve simultaneous large bitmap allocations.
var thumbnailSlot = make(chan struct{}, 1)

func attachmentThumbnail(ctx context.Context, path string) (ui.ImageSource, error) {
	select {
	case <-ctx.Done():
		return nil, nil
	case thumbnailSlot <- struct{}{}:
	}
	defer func() { <-thumbnailSlot }()
	if _, err := agent.CheckLocalFile(path); err != nil {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, agent.MaxImageBytes+1))
	if err != nil || len(raw) > agent.MaxImageBytes {
		return nil, nil
	}
	if mime, err := agent.RasterMIME(bytes.NewReader(raw)); err != nil || mime == "" {
		return nil, nil
	}
	b, err := ui.DecodeBitmapScaled(raw, 82)
	if err != nil {
		return nil, nil
	}
	return b, nil
}

func (a *App) attachmentTiles(t design.Tokens) {
	ui.Show(func() bool { return len(a.attachmentList()) > 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxHeight(112), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5), s.MinWidth(0)).Children(func() {
				ui.ForStore(a.attachmentList, func(att data.Attachment) string { return att.ID }, func(att *ui.Store[data.Attachment]) {
					file := att.Peek()
					ui.Row().Style(s.Width(188), s.MaxWidth(s.Fill), s.MinWidth(0), s.Height(43), s.Gap(7), s.Padding(4, 6), s.Align(s.Center), s.Background(t.Sunken), s.Radius(8)).Tooltip(func() string { return att.Get().Path }).Children(func() {
						if file.Kind == "image" && !file.Restored {
							thumb := ui.NewAsync(func() string { return att.Get().Path }, attachmentThumbnail)
							ui.ButtonBase().Label("预览附件 "+file.Label).OnClick(func() { a.openInputImage(att.Peek()) }).Style(s.Width(31), s.Height(31), s.NoShrink(true), s.Radius(5)).Children(func() { ui.Image(thumb).Style(s.Width(31), s.Height(31), s.Radius(5)) })
						} else {
							treeIcon(icons.Paperclip, 15)
						}
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(func() string { return att.Get().Label }).Style(s.FontSize(11.5), s.TextColor(t.TextPrimary), s.SingleLine(true), s.MinWidth(0))
							ui.Text(func() string {
								v := att.Get()
								if v.Kind == "canvas" {
									return v.Meta
								}
								mode := "路径引用"
								if v.Kind == "image" {
									switch a.currentComposerConfig().agent {
									case agent.Antigravity:
										mode = "图片或路径"
									default:
										mode = "图片"
									}
								}
								return fmt.Sprintf("%s · %s", mode, attachmentSize(v.Size))
							}).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.SingleLine(true), s.MinWidth(0))
						})
						iconButton(t, BtnGhost, BtnIconSM, icons.X, 11, "移除附件："+file.Label, "移除附件", func() { a.removeAttachment(file.ID) })
					})
				})
			})
		})
		ui.Show(func() bool { return a.host != nil && a.runningTurn() != nil }, func() {
			ui.Text("含附件的消息可加入待发，不支持立即插话。").Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
	})
}
func attachmentSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	if n >= 1<<10 {
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
