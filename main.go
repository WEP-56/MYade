package main

import (
	_ "embed"
	"log"
	"os"
	"slices"

	"myade/internal/app"
	"myade/internal/myademcp"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed resources/icon.png
var appIcon []byte

func main() {
	if len(os.Args) == 2 && os.Args[1] == myademcp.Flag {
		if myademcp.Run() != nil {
			os.Exit(1)
		}
		return
	}
	var a *app.App
	preview := slices.Contains(os.Args[1:], "--timeline-preview")
	if preview {
		a = app.NewTimelinePreview()
	} else {
		// A second shortcut launch should reveal the existing editor before
		// another process can read or write its session store.
		if !app.ClaimDesktop() {
			return
		}
		var err error
		a, err = app.NewDesktop()
		if err != nil {
			log.Print(err)
		}
	}
	title, stateKey := "MYade", "main"
	if preview {
		title, stateKey = "MYade · 聊天演练", ""
	}
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     title,
			Width:     1440,
			Height:    900,
			MinWidth:  960,
			MinHeight: 600,
			// Opens where the user left it last time.
			StateKey: stateKey,
			// MYade draws its own frame over the window's own shadow,
			// rounded corners and resizing edges.
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    42,
			HideWindowButtons: true,
			Transparent:       true,
			Vibrancy:          mygo.VibrancyMica,
			Content:           ui.View(a.View),
		})
		a.SetWindow(w)
		if !preview {
			a.BindDesktop(appIcon)
		}
		w.OnMaximize(func() { a.SetFloating(false) })
		w.OnUnmaximize(func() { a.SetFloating(true) })
	})
	runErr := mygo.App.Run()
	if err := a.Close(); err != nil {
		log.Print(err)
	}
	if runErr != nil {
		log.Fatal(runErr)
	}
}
