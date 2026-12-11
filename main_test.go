package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"myade/internal/app"
)

func TestMYadeViewRenders(t *testing.T) {
	a := app.New()
	tt := ui.NewTester(a.View, 1440, 900)
	if !tt.HasText("MYade") || !tt.HasText("还没有项目") || !tt.HasText("我们要构建什么？") || tt.HasText("lumina-web") {
		t.Fatalf("initial view did not render: %q", tt.Texts())
	}
}
