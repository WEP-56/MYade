package app

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/scenes"
)

// Separate from sessions.json: a few keystrokes must not rewrite years of
// transcripts. Windows startup/tray preferences belong to the platform.
const maxUIBytes = 8 << 20

var errUITooLarge = errors.New("本地草稿和偏好超过 8 MiB")

type uiSnapshot struct {
	Version                           int
	OnboardingPending                 bool `json:",omitempty"`
	Appearance                        design.Appearance
	Voice                             voicePreferences
	FloatingPreview, LeftOpen         bool
	LeftWidth, WorkspaceWidth         float32
	CanvasBridge, AutoAttachSelection bool
	IntelligentUI                     bool
	BuiltInMCP                        bool            `json:",omitempty"`
	DesignMCP                         map[string]bool `json:",omitempty"`
	DisabledAgents                    map[string]bool `json:",omitempty"`
	Project, Agent, Model, Effort     string
	OpenPanes                         map[string]bool
	Drafts                            map[string]localDraft
	Queued                            map[string]localDraft `json:",omitempty"`
	Pictures                          []string              // managed clipboard names only, never arbitrary paths
}

type localDraft struct {
	Text  string
	Files []data.Attachment
}

func (a *App) savedDrafts() map[string]localDraft {
	drafts := make(map[string]localDraft, len(a.drafts)+1)
	put := func(id, text string, files []data.Attachment) {
		if text == "" && len(files) == 0 {
			delete(drafts, id)
			return
		}
		drafts[id] = localDraft{text, slices.Clone(files)}
	}
	for id, text := range a.drafts {
		put(id, text, nil)
	}
	for id, files := range a.attachmentDrafts {
		put(id, a.drafts[id], files)
	}
	put(a.composerKey(), a.draft.Peek(), a.attachments)
	// A temporary rewind is not a committed turn. As for committedMessages,
	// save the state to which undo would return, even for a parked edit.
	for id, edit := range a.edits {
		put(id, edit.draft, edit.files)
	}
	return drafts
}

func (a *App) preferencesSnapshot() *uiSnapshot {
	ext := a.extensions.Peek()
	p := &uiSnapshot{
		Version: 1, Voice: a.voice.preferences(), Appearance: a.appearance.Peek(), FloatingPreview: a.floatingPreview.Peek(),
		LeftOpen: a.leftOpen.Peek(), LeftWidth: a.leftWidth.Peek(), WorkspaceWidth: a.workspaceWidth.Peek(),
		CanvasBridge: ext.CanvasBridge, AutoAttachSelection: ext.AutoAttachSelection, BuiltInMCP: ext.BuiltInMCP, IntelligentUI: ext.IntelligentUI,
		DesignMCP:      maps.Clone(a.designs.enabled.Peek()),
		DisabledAgents: a.disabledAgents(),
		Project:        a.draftProject.Peek(), Agent: a.draftAgent.Peek(), Model: a.draftModel.Peek(), Effort: a.draftEffort.Peek(),
		OpenPanes: maps.Clone(a.openPanes), Drafts: a.savedDrafts(),
	}
	p.OnboardingPending = a.setupPending
	p.OpenPanes[a.composerKey()] = a.workspaceOpen.Peek()
	rememberPictures := func(d localDraft) {
		for _, file := range d.Files {
			if a.ownedPictures[file.Path] {
				p.Pictures = append(p.Pictures, filepath.Base(file.Path))
			}
		}
	}
	for _, d := range p.Drafts {
		rememberPictures(d)
	}
	p.Queued = make(map[string]localDraft, len(a.queued))
	for id, q := range a.queued {
		// Persist content only. Consent to send belongs to a live turn.
		p.Queued[id] = localDraft{q.Text, slices.Clone(q.Files)}
		rememberPictures(q.localDraft)
	}
	return p
}

func (a *App) watchPreferences(c *ui.Context) {
	if a.local == nil || a.local.preferences == "" {
		return
	}
	var cancel func()
	first := true
	ui.Effect(func() {
		a.appearance.Get()
		a.voice.enabled.Get()
		a.voice.autoSend.Get()
		a.voice.model.Get()
		a.voice.shortcut.Get()
		a.floatingPreview.Get()
		a.leftOpen.Get()
		a.leftWidth.Get()
		a.workspaceWidth.Get()
		a.workspaceOpen.Get()
		a.extensions.Get()
		a.activeConv.Get()
		a.draftProject.Get()
		a.draftAgent.Get()
		a.draftModel.Get()
		a.draftEffort.Get()
		a.draft.Get()
		a.attachRev.Get()
		a.editMessage.Get()
		if first {
			first = false
			return
		}
		if cancel != nil {
			cancel()
		}
		cancel = c.After(400*time.Millisecond, a.savePreferences)
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
}

func (a *App) savePreferences() {
	if l := a.local; l != nil && l.preferences != "" {
		l.enqueue(localBatch{ui: a.preferencesSnapshot()})
	}
}

// FlushPreferences is the session-ending barrier when the platform may
// terminate without returning from the event loop. UI thread only.
func (a *App) FlushPreferences() error {
	l := a.local
	if l == nil || l.preferences == "" {
		return nil
	}
	done := make(chan error, 1)
	l.enqueue(localBatch{ui: a.preferencesSnapshot(), flush: done})
	return <-done
}

func (a *App) loadPreferences(file string) error {
	info, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("偏好文件不是普通文件")
	}
	if info.Size() > maxUIBytes {
		return errUITooLarge
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxUIBytes+1))
	if err != nil {
		return err
	}
	if len(b) > maxUIBytes {
		return errUITooLarge
	}
	p := uiSnapshot{Appearance: design.DefaultAppearance, LeftOpen: true, FloatingPreview: true,
		CanvasBridge: data.DefaultExtensions.CanvasBridge, AutoAttachSelection: data.DefaultExtensions.AutoAttachSelection, IntelligentUI: data.DefaultExtensions.IntelligentUI}
	if err = json.Unmarshal(b, &p); err != nil {
		return err
	}
	if p.Version != 1 {
		return errors.New("不支持的偏好文件版本")
	}
	a.setupPending = a.starting.Peek() && p.OnboardingPending
	ap := p.Appearance
	if ap.Scene != scenes.Off && scenes.Name(ap.Scene) == "" {
		ap.Scene = ""
	}
	if !slices.Contains(design.ThemeOrder, ap.Theme) {
		ap.Theme = design.DefaultAppearance.Theme
	}
	if _, err := s.ParseHex(ap.Accent); err != nil {
		ap.Accent = design.DefaultAppearance.Accent
	}
	ap.AmbientTint = clampF(ap.AmbientTint, 0, 100)
	ap.Material = []design.Material{design.MaterialMica, design.MaterialSolid, design.MaterialDots}[intMaterial(ap.Material)]
	ap.FontScale = []design.FontScale{design.FontCompact, design.FontNormal, design.FontRelaxed}[intFontScale(ap.FontScale)]
	ap.MonoFont = []design.MonoFont{design.MonoJetBrains, design.MonoCascadia, design.MonoConsolas}[intMonoFont(ap.MonoFont)]
	a.appearance.Set(ap)
	a.voice.load(p.Voice)
	a.floatingPreview.Set(p.FloatingPreview)
	a.leftOpen.Set(p.LeftOpen)
	if p.LeftWidth > 0 {
		a.leftWidth.Set(clampF(p.LeftWidth, minSideWidth, maxSideWidth))
	}
	if p.WorkspaceWidth > 0 {
		a.workspaceWidth.Set(clampF(p.WorkspaceWidth, minWorkspace, 8192))
	}
	ext := a.extensions.Peek()
	ext.CanvasBridge, ext.AutoAttachSelection, ext.BuiltInMCP = p.CanvasBridge, p.AutoAttachSelection, p.BuiltInMCP
	ext.IntelligentUI = p.IntelligentUI
	a.extensions.Set(ext)
	for id, enabled := range p.DesignMCP {
		if !enabled || a.projectByID(id).ID == "" {
			delete(p.DesignMCP, id)
		}
	}
	a.designs.enabled.Set(p.DesignMCP)
	a.applyDisabledAgents(p.DisabledAgents)
	if ag := a.agent(p.Agent); ag != nil && ag.Enabled {
		a.draftAgent.Set(ag.ID)
		if p.Model != "" {
			a.draftModel.Set(p.Model)
		}
		if p.Effort != "" {
			a.draftEffort.Set(p.Effort)
		}
	}
	// Never restore a permission grant, a running tool or browser content.
	a.draftProject.Set(a.projectByID(p.Project).ID)
	keys := map[string]bool{"new:": true}
	for _, proj := range a.projects {
		keys["new:"+proj.ID] = true
	}
	for _, conv := range a.convs {
		keys[conv.ID] = true
	}
	for key, open := range p.OpenPanes {
		if keys[key] && open {
			a.openPanes[key] = true
		}
	}
	a.attachmentDrafts = make(map[string][]data.Attachment)
	a.ownedPictures = make(map[string]bool)
	restoreFiles := func(draft localDraft) []data.Attachment {
		var files []data.Attachment
		seen := map[string]bool{}
		for _, att := range draft.Files {
			if len(seen) >= agent.MaxAttachments || seen[att.ID] || att.ID == "" || att.Label == "" || !filepath.IsAbs(att.Path) || filepath.Clean(att.Path) != att.Path || strings.HasPrefix(filepath.ToSlash(att.Path), "//") || strings.ContainsAny(att.Path, "\x00\r\n") {
				continue
			}
			if att.Kind != "image" && att.Kind != "file" && att.Kind != "reference" {
				continue
			}
			seen[att.ID] = true
			att.Restored = true
			files = append(files, att)
			if att.Kind == "image" && a.managedPicture(att.Path) && slices.Contains(p.Pictures, filepath.Base(att.Path)) {
				a.ownedPictures[att.Path] = true
			}
		}
		return files
	}
	for key, draft := range p.Drafts {
		if !keys[key] {
			continue
		}
		if draft.Text != "" {
			a.drafts[key] = draft.Text
		}
		if files := restoreFiles(draft); len(files) != 0 {
			a.attachmentDrafts[key] = files
		}
	}
	for _, c := range a.convs {
		if d, ok := p.Queued[c.ID]; ok {
			d.Files = restoreFiles(d)
			if d.Text != "" || len(d.Files) > 0 {
				a.queued[c.ID] = &queuedPrompt{localDraft: d}
			}
		}
	}
	a.restoreComposer()
	return nil
}

var pasteName = regexp.MustCompile("^myade-paste-[0-9]+[.](png|jpeg|webp|gif)$")

func (a *App) managedPicture(path string) bool {
	return a.local != nil && filepath.Dir(path) == filepath.Join(filepath.Dir(a.local.path), "attachments") && pasteName.MatchString(filepath.Base(path))
}

func (a *App) removePicture(path string) error {
	if a.local == nil {
		return os.Remove(path) // offline: only current-process temporary paths
	}
	if !a.managedPicture(path) {
		return errors.New("非剪贴板图片")
	}
	root, err := os.OpenRoot(filepath.Dir(a.local.path))
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat("attachments")
	if err != nil || !info.IsDir() {
		return errors.New("图片目录已改变")
	}
	return root.Remove(filepath.Join("attachments", filepath.Base(path)))
}
