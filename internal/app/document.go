package app

import (
	"runtime"

	"myade/internal/workspace"
)

const desktopFileManager = runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux"

func canOpenDocument(name string) bool {
	return desktopFileManager && workspace.DocumentType(name) != ""
}

func (a *App) openDocument(root, name string) {
	a.documentAction(root, name, true)
}

func (a *App) revealDocument(root, name string) {
	a.documentAction(root, name, false)
}

func (a *App) documentAction(root, name string, open bool) {
	if !desktopFileManager || root == "" || root != a.projectRoot() {
		a.pushToast("请先选择文件所在的工作区", "warn")
		return
	}
	full, err := workspace.DocumentPath(root, name, open)
	if err != nil {
		a.pushToast(err.Error(), "warn")
		return
	}
	if !open {
		a.showItemInFolder(full)
		return
	}
	if err := a.openPath(full); err != nil {
		a.pushToast("无法打开此文件，请检查系统默认应用", "warn")
	}
}
