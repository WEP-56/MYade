package app

import (
	"bytes"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo"
	"golang.org/x/image/draw"
	"golang.org/x/sys/windows"
)

// MyGo consumes the login flag before main. Preserve that one bit for the
// handoff, so a redundant system launch doesn't pop an existing editor open.
const loginHandoff = "--myade-login-handoff"

// ClaimDesktop must precede NewDesktop, which starts the session writer.
func ClaimDesktop() bool {
	if mygo.App.WasOpenedAtLogin() {
		args := os.Args
		os.Args = []string{args[0], loginHandoff}
		defer func() { os.Args = args }()
	}
	return mygo.App.RequestSingleInstanceLock()
}

// BindDesktop is called once after MyGo is ready, never in timeline preview.
func (a *App) BindDesktop(icon []byte) {
	w := a.win
	show := func() {
		if w.IsDestroyed() {
			return
		}
		w.Show()
		if w.IsMinimized() {
			w.Restore()
		}
		w.Focus()
	}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if !slices.Contains(args, loginHandoff) {
			show()
		}
	})
	d := &desktopState{
		login:      mygo.App.OpenAtLogin,
		shellReady: func() bool { return windows.GetShellWindow() != 0 },
		hide:       w.Hide, minimize: w.Minimize,
		createTray: func() (func(), error) { return newWindowsTray(icon, show, mygo.App.Quit) },
	}
	// A temporary go run or development binary is not a stable login target.
	if mygo.App.IsPackaged() && !mygo.IsDev() {
		d.setLogin = mygo.App.SetOpenAtLogin
	}
	if root, err := os.UserConfigDir(); err == nil {
		d.path = filepath.Join(root, "MYade", "tray.json")
		if err := d.restore(); err != nil {
			d.restoreWarning = "无法恢复托盘设置，本次关闭窗口将退出。可重新开启托盘图标。"
			log.Print("MYade 托盘设置：", err)
		}
	}
	a.desktop = d
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		d.quitting = true
		if e.SessionEnding {
			if err := a.FlushPreferences(); err != nil {
				log.Print("MYade 保存偏好：", err)
			}
		}
	})
	mygo.App.OnQuitCanceled(func() { d.quitting = false })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { d.destroyTray() })
	w.OnClose(func(e *mygo.CloseEvent) {
		if w.IsVisible() && d.interceptClose() {
			e.PreventDefault()
		}
	})
}

func newWindowsTray(icon []byte, show, quit func()) (func(), error) {
	src, err := png.Decode(bytes.NewReader(icon))
	if err != nil {
		return nil, err
	}
	small := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, small); err != nil {
		return nil, err
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "dev.myade.app", ToolTip: "MYade", Icon: buf.Bytes()})
	if err != nil {
		return nil, err
	}
	menu := trayMenu(show, quit)
	tray.OnClick(show)
	// Bind only for this popup, keeping left-click activation intact.
	tray.OnRightClick(func() {
		tray.SetMenu(menu)
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})
	return tray.Destroy, nil
}
