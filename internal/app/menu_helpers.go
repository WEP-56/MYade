package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
)

func menuDivider(t design.Tokens, m *ui.MenuParts) {
	m.Separator().Style(s.Height(1), s.Margin(3, 5), s.Background(t.SurfaceHover))
}

func (a *App) copyMenuText(text, success string) {
	if text == "" {
		return
	}
	ui.Current().WriteClipboardThen(text, func(err error) {
		if err != nil {
			a.pushToast("无法写入剪贴板", "warn")
			return
		}
		a.pushToast(success, "neutral")
	})
}
