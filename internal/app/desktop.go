package app

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// Login is deliberately not a file preference. The switch reads Windows'
// current state and only an explicit change can update it.
type trayPreferences struct {
	Show        bool `json:"show"`
	CloseToTray bool `json:"closeToTray"`
}

type trayFile struct {
	Version int `json:"version"`
	trayPreferences
}

// All callbacks run on the UI thread. A nil removeTray means there is no
// live tray icon and the window must never be hidden on close.
type desktopState struct {
	path           string
	prefs          trayPreferences
	restoreWarning string
	quitting       bool
	login          func() bool
	setLogin       func(bool) error
	createTray     func() (remove func(), err error)
	removeTray     func()
	shellReady     func() bool
	hide, minimize func()
}

func (d *desktopState) restore() error {
	f, err := os.Open(d.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	const maxSize = 4096
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return err
	}
	var p trayFile
	if len(b) > maxSize || json.Unmarshal(b, &p) != nil || p.Version != 1 || (p.CloseToTray && !p.Show) {
		return errors.New("无效的托盘设置")
	}
	if p.Show {
		remove, err := d.createTray()
		if err != nil {
			return err
		}
		d.removeTray = remove
		d.prefs = p.trayPreferences
	}
	return nil
}

func (d *desktopState) destroyTray() {
	if d.removeTray != nil {
		d.removeTray()
		d.removeTray = nil
	}
}

func (d *desktopState) changeTray(next trayPreferences) error {
	created := next.Show && d.removeTray == nil
	if created {
		if !d.shellReady() {
			return errors.New("Windows 托盘暂不可用")
		}
		remove, err := d.createTray()
		if err != nil {
			return errors.New("无法创建托盘图标")
		}
		d.removeTray = remove
	}
	if err := writeTrayPreferences(d.path, next); err != nil {
		if created {
			d.destroyTray()
		}
		return errors.New("无法保存托盘设置，已保留原设置")
	}
	d.restoreWarning = ""
	d.prefs = next
	if !next.Show {
		d.destroyTray()
	}
	return nil
}

func writeTrayPreferences(path string, p trayPreferences) error {
	if path == "" {
		return errors.New("no settings directory")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tray-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(trayFile{Version: 1, trayPreferences: p})
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// interceptClose is for the custom X and OS close requests alike. A full
// app quit (including logout) always takes precedence over close-to-tray.
func (d *desktopState) interceptClose() bool {
	if d.quitting || !d.prefs.CloseToTray || d.removeTray == nil {
		return false
	}
	// Explorer may be restarting. Never strand the editor in a hidden
	// window; a minimized window is still in Alt+Tab and the taskbar.
	if d.shellReady() {
		d.hide()
	} else {
		d.minimize()
	}
	return true
}

func trayMenu(show, quit func()) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示 MYade", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
		mygo.Separator(),
		{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { quit() }},
	})
}
