package app

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
)

func TestCampHero(t *testing.T) {
	if campDawn() == nil || campDusk() == nil {
		t.Fatal("missing camp backdrop")
	}
	for _, id := range []design.ThemeID{design.MicaLight, design.SlateDark} {
		t.Run(string(id), func(t *testing.T) {
			a := New()
			ap := design.DefaultAppearance
			ap.Theme = id
			palette := design.Derive(ap)
			selected := ui.NewSignal("")
			players := make([]campAgent, len(data.Agents))
			for i, ag := range data.Agents {
				players[i].Agent = ag
				if _, ok := campRows[ag.Icon]; !ok {
					t.Fatal("missing actor", ag.ID)
				}
			}
			players[0].Needs = 1
			players[1].Working = 1
			players[2].Done = 1
			players[4].Working = 2
			n := ui.NewSignal(len(players))
			collapsed := ui.NewSignal(false)
			v := liveTestUI{Tester: ui.NewTester(func() {
				ui.Column().Hidden(collapsed.Get).Children(func() {
					a.campHero(palette, selected, func() []campAgent { return players[:n.Get()] })
				})
			}, 1050, 226), app: a}
			defer v.Close()
			v.Advance(time.Second)
			v.capture(t, "camp-"+string(id))
			v.click(t, "筛选：Codex")
			if selected.Peek() != "codex" {
				t.Fatal("filter")
			}
			v.Advance(190 * time.Millisecond)
			v.capture(t, "camp-picked-"+string(id))
			v.click(t, "筛选：Codex")
			if selected.Peek() != "" {
				t.Fatal("did not toggle")
			}
			v.click(t, "筛选：Pi")
			if err := v.Focus("筛选：全部"); err != nil {
				t.Fatal(err)
			}
			v.Key(0, ui.KeyEnter)
			v.Frame()
			if selected.Peek() != "" {
				t.Fatal("did not clear")
			}
			v.MoveTo(ui.Point{X: 310, Y: 8})
			v.Advance(time.Second)
			motion := func(want bool) {
				t.Helper()
				v.Frame()
				before := bytes.Clone(v.Image().Pix)
				v.Advance(260 * time.Millisecond)
				if bytes.Equal(before, v.Image().Pix) == want {
					t.Fatalf("camp motion want %v", want)
				}
			}
			motion(true)
			v.SetReduceMotion(true)
			motion(false)
			v.SetReduceMotion(false)
			v.SetWindowActive(false)
			motion(false)
			v.SetWindowActive(true)
			motion(true)
			v.SetWindowHidden(true)
			motion(false)
			v.Advance(5 * time.Second)
			if v.Timers() != 0 {
				t.Fatalf("background repaints: %d", v.Timers())
			}
			v.SetWindowHidden(false)
			v.Frame()
			collapsed.Set(true)
			v.Frame()
			v.Advance(5 * time.Second)
			if v.Timers() != 0 {
				t.Fatalf("invisible hero repaints: %d", v.Timers())
			}
			collapsed.Set(false)
			v.Frame()
			v.SetScale(1.25)
			v.Resize(340, 180)
			v.Frame()
			v.capture(t, "camp-narrow-"+string(id))
			for _, ag := range data.Agents {
				b, ok := v.Find("筛选：" + ag.Name)
				if !ok || b.X < 0 || b.W < 44 || b.X+b.W > 341 {
					t.Errorf("clipped %s: %v", ag.Name, b)
				}
			}
			if err := v.Focus("筛选：Codex"); err != nil {
				t.Fatal(err)
			}
			v.Key(0, ui.KeyTab)
			v.Key(0, ui.KeySpace)
			v.Frame()
			if selected.Peek() != players[1].Agent.ID {
				t.Fatalf("tab then space: %s", selected.Peek())
			}
			n.Set(1)
			v.Frame()
			if _, ok := v.Find("筛选：Pi"); ok {
				t.Fatal("disabled still here")
			}
			n.Set(0)
			v.Frame()
			v.click(t, "管理 Agent")
			if a.settingsTab.Peek() != "agents" || !a.settingsOpen.Peek() {
				t.Fatal("settings")
			}
			if len(v.Untracked())+len(v.StaticEffects()) > 0 {
				t.Fatal(v.Untracked(), v.StaticEffects())
			}
		})
	}
}
