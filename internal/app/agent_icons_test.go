package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// Check final pixels, not just parsed SVGs: switching back to ui.Icon would
// silently turn all the two-tone and gradient marks into flat masks.
func TestAgentIconColors(t *testing.T) {
	for _, id := range []design.ThemeID{design.MicaLight, design.SlateDark} {
		t.Run(string(id), func(t *testing.T) {
			ap := design.DefaultAppearance
			ap.Theme = id
			tokens := design.Derive(ap)
			v := liveTestUI{Tester: ui.NewTester(func() {
				ui.Themed(func() *ui.Theme { return design.Theme(tokens) }).Style(s.Background(tokens.Surface)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Padding(4)).Children(func() {
						for _, ag := range data.Agents {
							agentIcon(ag.Icon, ag.Color, 18).Label(ag.Name)
						}
					})
				})
			}, float32(26*len(data.Agents)), 26)}
			defer v.Close()
			v.capture(t, "agents-"+string(id))
			img := v.Image()
			for _, ag := range data.Agents {
				r, ok := v.Find(ag.Name)
				if !ok || r.W != 18 || r.H != 18 {
					t.Fatalf("lost %s slot: %v", ag.Name, r)
				}
				var warm, cool, ink int
				for x := int(r.X); x < int(r.X+r.W); x++ {
					for y := int(r.Y); y < int(r.Y+r.H); y++ {
						p := img.RGBAAt(x, y)
						if int(p.R)-int(p.B) > 45 {
							warm++
						}
						if int(p.B)-int(p.R) > 45 {
							cool++
						}
						if tokens.IsDark && p.R > 225 || !tokens.IsDark && p.R < 45 {
							ink++
						}
					}
				}
				valid := true
				switch ag.Icon {
				case icons.AgentCodex:
					valid = cool > 35
				case icons.AgentClaude:
					valid = warm > 60
				case icons.AgentPi, icons.AgentAntigravity:
					valid = warm > 3 && cool > 12
				case icons.AgentOpenCode:
					valid = ink > 55
				}
				if !valid {
					t.Errorf("%s missing native colors/contrast: warm=%d cool=%d ink=%d", ag.Name, warm, cool, ink)
				}
			}
		})
	}
}
