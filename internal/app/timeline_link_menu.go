package app

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/workspace"
)

// A menu belongs to the hit link run, never the paragraph around it.
// Keep the raw address for copying; only the validated target can be opened.
func (a *App) chatLinkMenu(m *ui.Menu, dest string) {
	target := previewOf(dest)
	switch target.kind {
	case "网页":
		m.Item("在 MYade 中预览").OnClick(func() { a.activatePreview(target.address) })
		m.Item("在系统浏览器中打开").OnClick(func() { ui.Current().OpenURL(target.address) })
	case "文件":
		if root := a.projectRoot(); root != "" {
			if loc, err := workspace.Resolve(root, target.address); err == nil {
				a.chatFileItems(m, root, loc)
			}
		}
	}
	m.Item("复制地址").OnClick(func() { ui.Current().WriteClipboard(dest) })
	m.Separator()
	m.EditItems()
}

func (a *App) chatFileItems(m *ui.Menu, root string, loc workspace.Location) {
	label := "在 MYade 中预览"
	if designPath(loc.Path) {
		label = "在设计画布中打开"
	}
	m.Item(label).OnClick(func() {
		if a.projectRoot() == root {
			a.previewLocation(loc)
		}
	})
	if canOpenDocument(loc.Path) {
		m.Item("用系统默认应用打开").OnClick(func() { a.openDocument(root, loc.Path) })
	}
	if desktopFileManager {
		m.Item("在文件管理器中定位").OnClick(func() { a.revealDocument(root, loc.Path) })
	}
}

// An attachment has a literal local path, not a URL. Do not unescape a %
// sequence, strip a #L suffix, or infer a file from the display label.
func (a *App) chatAttachmentMenu(m *ui.Menu, att data.Attachment) {
	root := a.projectRoot()
	if (att.Kind == "file" || att.Kind == "image" || att.Kind == "reference") && filepath.IsAbs(att.Path) &&
		!strings.HasPrefix(filepath.ToSlash(att.Path), "//") && !strings.ContainsAny(att.Path, "\x00\r\n") {
		if rel, err := filepath.Rel(root, att.Path); err == nil && filepath.IsAbs(root) && rel != "." && filepath.IsLocal(rel) {
			a.chatFileItems(m, root, workspace.Location{Path: filepath.ToSlash(rel)})
		}
		m.Item("复制文件路径").OnClick(func() { ui.Current().WriteClipboard(att.Path) })
		m.Separator()
	}
	m.EditItems()
}
