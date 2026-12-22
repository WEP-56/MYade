package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"myade/internal/data"
)

func (a *App) uid(prefix string) string {
	a.seq++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), a.seq)
}
func nowTime() string { return time.Now().Format("15:04") }
func shortTitle(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return "新会话"
	}
	r := []rune(text)
	if len(r) > 26 {
		return string(r[:26]) + "…"
	}
	return text
}
func (a *App) mutateConv(id string, change func(*data.Conversation)) {
	if c := a.convByID(id); c != nil {
		change(c)
		a.bump(a.convRev)
		a.saveLocal()
	}
}
func (a *App) clearDraft() {
	a.cancelVoice()
	a.editMessage.Set("")
	a.draft.Set("")
	a.attachments = nil
	a.bump(a.attachRev)
}
func (a *App) resetComposer() {
	a.clearDraft()
	a.draftCanvas, a.draftStrokes = nil, nil
	a.canvasPast, a.canvasFuture = nil, nil
	a.canvasSel.Set("")
	a.canvasEdit.Set("")
	a.bump(a.canvasRev)
	a.bump(a.canvasHistRev)
}

// Unsaved conversations have their own slots, including the one before
// the first workspace is chosen. Hidden projects keep their original IDs.
func (a *App) composerKey() string {
	if id := a.activeConv.Peek(); id != "" {
		return id
	}
	return "new:" + a.draftProject.Peek()
}

func (a *App) parkComposer() {
	key := a.composerKey()
	a.openPanes[key] = a.workspaceOpen.Peek()
	a.stashAttachmentDraft(key)
	if text := a.draft.Peek(); text != "" {
		a.drafts[key] = text
	} else {
		delete(a.drafts, key)
	}
}

func (a *App) restoreComposer() {
	key := a.composerKey()
	a.workspaceOpen.Set(a.openPanes[key])
	a.draft.Set(a.drafts[key])
	delete(a.drafts, key)
	a.restoreAttachmentDraft(key)
}

func (a *App) leaveComposer() {
	a.cancelHistoryRead()
	a.releaseIdleCodex(a.activeConversation())
	a.parkComposer()
	a.resetComposer()
}
func (a *App) startNewSession(projectID string) {
	a.closeLibrary()
	a.leaveComposer()
	if a.host != nil {
		a.permission.Set(data.PermissionSupervised)
	}
	a.activeConv.Set("")
	a.draftProject.Set(a.projectByID(projectID).ID)
	a.restoreComposer()
	if a.host != nil {
		a.probeModels()
	}
}
func (a *App) changeDraftAgent(id string) {
	if !a.agentEnabled(id) || a.activeConv.Peek() != "" || a.draftAgent.Peek() == id {
		return
	}
	a.draftAgent.Set(id)
	a.draftModel.Set("default")
	a.draftEffort.Set("default")
	a.permission.Set(data.PermissionSupervised)
	if a.host != nil {
		a.probeModels()
	}
}
func (a *App) canCreateSession() bool {
	if a.host != nil && a.waitingForModels() {
		return false
	}
	return a.projectByID(a.draftProject.Get()).ID != "" && a.agentEnabled(a.draftAgent.Get()) && (a.host == nil || strings.TrimSpace(a.draft.Get()) != "" || len(a.attachmentList()) > 0)
}
func (a *App) createSession() {
	if a.activeConv.Peek() != "" || !a.canCreateSession() {
		return
	}
	text := strings.TrimSpace(a.draft.Peek())
	project := a.projectByID(a.draftProject.Peek())
	id := a.uid("session")
	c := data.Conversation{ID: id, ProjectID: project.ID, Title: shortTitle(text), AgentID: a.draftAgent.Peek(), Model: a.draftModel.Peek(), Effort: a.draftEffort.Peek(), PermissionMode: a.permission.Peek(), UpdatedAt: nowTime(), CanvasItems: a.draftCanvas, CanvasStrokes: a.draftStrokes}
	if text == "" && len(a.attachments) > 0 {
		c.Title = shortTitle(a.attachments[0].Label)
	}
	if text != "" || len(a.attachments) > 0 {
		m := a.localMessage(text)
		if a.timelinePreview {
			m.Turn = a.previewTurn()
		}
		if !a.startLive(&c, &m, project.Path) {
			return
		}
		c.Messages = []data.Message{m}
	}
	a.convs = append([]data.Conversation{c}, a.convs...)
	a.bump(a.convRev)
	a.setProjectExpanded(project.ID, true)
	a.openPanes[a.composerKey()] = a.workspaceOpen.Peek()
	a.resetComposer()
	a.activeConv.Set(id)
	a.saveLocal()
}
func messageTitle(m data.Message) string {
	if m.Content == "" && len(m.Attachments) > 0 {
		return shortTitle(m.Attachments[0].Label)
	}
	return shortTitle(m.Content)
}

func (a *App) localMessage(text string) data.Message {
	return data.Message{ID: a.uid("message"), Role: "user", Content: text, Timestamp: nowTime(), Attachments: append([]data.Attachment(nil), a.attachments...)}
}
func (a *App) submit() {
	if a.host != nil && a.handleSlash() {
		return
	}
	if a.viewingChatImageNow() {
		a.submitImage(a.imageViewer.Peek())
		return
	}
	a.submitDraft()
}

func (a *App) submitDraft() bool {
	if a.composerUnavailable() {
		return false // The composer already explains how to re-enable the provider.
	}
	if a.activeConv.Peek() == "" {
		a.createSession()
		return a.activeConv.Peek() != ""
	}
	c := a.activeConversation()
	text := strings.TrimSpace(a.draft.Peek())
	if c == nil || c.Archived || (a.handoffPending() && a.waitingForModels()) {
		return false
	}
	if a.runningTurn() != nil {
		before := a.queued[c.ID]
		a.queueDraft(c)
		return before == nil && a.queued[c.ID] != nil
	}
	if text == "" && len(a.attachments) == 0 {
		return false
	}
	id, edit := c.ID, a.edits[c.ID]
	if edit != nil && edit.tail[len(edit.tail)-1].ID != a.editMessage.Peek() {
		a.pushToast("此消息已不能撤回", "warn")
		return false
	}
	m := a.localMessage(text)
	if a.timelinePreview {
		m.Turn = a.previewTurn()
	}
	if !a.startLive(c, &m, a.projectByID(c.ProjectID).Path) {
		return false
	}
	delete(a.edits, id)
	a.mutateConv(id, func(c *data.Conversation) {
		if len(c.Messages) == 0 && (c.Title == "新会话" || (edit != nil && c.Title == messageTitle(edit.tail[0]))) {
			c.Title = messageTitle(m)
		}
		c.UpdatedAt = nowTime()
		if edit != nil {
			expireFollowUps(c)
		}
		c.Messages = append(c.Messages, m)
	})
	if edit != nil {
		a.restoreBeforeEdit(edit)
	} else {
		a.clearDraft()
	}
	return true
}

func (a *App) openProjectDialog() {
	a.projectName.Set("")
	a.projectPath.Set("")
	a.projectError.Set("")
	a.addProjectOpen.Set(true)
}
func (a *App) pickProjectFolder() {
	path, err := a.pickDirectory()
	if err != nil {
		a.projectError.Set("无法打开目录选择器：" + err.Error())
		return
	}
	if path == "" {
		return
	}
	a.projectError.Set("")
	path = filepath.Clean(path)
	a.projectPath.Set(path)
	if strings.TrimSpace(a.projectName.Peek()) == "" {
		a.projectName.Set(filepath.Base(path))
	}
}
func (a *App) nativeProjectFolder() (string, error) {
	dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择本地工作区目录", Directory: true})
	if err != nil || len(dirs) == 0 {
		return "", err
	}
	return dirs[0], nil
}
func (a *App) addProject() {
	name, path := strings.TrimSpace(a.projectName.Peek()), a.projectPath.Peek()
	if path == "" {
		return
	}
	if name == "" {
		name = filepath.Base(path)
	}
	p, err := a.importProject(name, path)
	if err != nil {
		a.projectError.Set(err.Error())
		return
	}
	a.addProjectOpen.Set(false)
	if a.extensionTab.Peek() == designTab {
		a.designs.chooseProject(p.ID)
	} else if a.activeConv.Peek() == "" {
		a.chooseAttachmentProject(p.ID)
	} else {
		a.startNewSession(p.ID)
	}
	a.setProjectExpanded(p.ID, true)
}
func (a *App) importProject(name, path string) (data.Project, error) {
	if !filepath.IsAbs(path) {
		return data.Project{}, errors.New("请选择本机目录的绝对路径")
	}
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil || !st.IsDir() {
		return data.Project{}, errors.New("目录不存在或无法访问，请重新选择")
	}
	for i, p := range a.projects {
		equal := p.Path == path || (runtime.GOOS == "windows" && strings.EqualFold(p.Path, path))
		if !equal {
			if existing, e := os.Stat(p.Path); e == nil {
				equal = os.SameFile(st, existing)
			}
		}
		if equal {
			if !p.Hidden {
				return p, nil
			}
			return a.addValidatedProject(name, path, i, true), nil
		}
	}
	return a.addValidatedProject(name, path, -1, true), nil
}

// The ordinary picker and the onboarding batch share ID/reconnection
// semantics. The latter publishes and persists only one final snapshot.
func (a *App) addValidatedProject(name, path string, restore int, publish bool) data.Project {
	var p data.Project
	if restore >= 0 {
		p = a.projects[restore]
		p.Hidden, p.Expanded, p.Path = false, true, path
		a.projects[restore] = p
	} else {
		p = data.Project{ID: a.uid("project"), Name: name, Path: path, Expanded: true}
		a.projects = append(a.projects, p)
	}
	if publish {
		a.bump(a.projRev)
		a.saveLocal()
	}
	return p
}
func (a *App) openRename(kind, id string) {
	var name string
	if kind == "project" {
		name = a.projectByID(id).Name
	} else if c := a.convByID(id); c != nil {
		name = c.Title
	}
	if name == "" {
		return
	}
	a.renameKind, a.renameID = kind, id
	a.renameText.Set(name)
	a.renameOpen.Set(true)
}
func (a *App) rename() {
	text := strings.TrimSpace(a.renameText.Peek())
	if text == "" {
		return
	}
	if a.renameKind == "project" {
		for i := range a.projects {
			if a.projects[i].ID == a.renameID {
				a.projects[i].Name = text
				a.bump(a.projRev)
				a.saveLocal()
				break
			}
		}
	} else {
		a.mutateConv(a.renameID, func(c *data.Conversation) { c.Title = text })
	}
	a.renameOpen.Set(false)
}

func (a *App) attachCanvas() {
	n := len(a.canvasItems()) + len(a.canvasStrokes())
	if n == 0 {
		a.pushToast("画布还是空的", "neutral")
		return
	}
	a.addAttachment(data.Attachment{ID: "canvas", Kind: "canvas", Label: "设计画布", Meta: fmt.Sprintf("%d 个元素", n)})
}

func (a *App) attachLocalFiles() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择附件", Multiple: true})
	if err != nil {
		a.pushToast("无法选择附件："+err.Error(), "warn")
		return
	}
	a.attachPaths(paths)
}
