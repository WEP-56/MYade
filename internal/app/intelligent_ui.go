package app

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/intelligentui"
)

// Signals belong to the mounted surface. The persisted snapshot is immutable,
// and input edits do not remount the component tree.
type uiFields struct {
	text   map[string]*ui.Signal[string]
	number map[string]*ui.Signal[float64]
	choice map[string]*ui.Signal[bool]
}

func newUIFields(fields map[string]any) uiFields {
	f := uiFields{map[string]*ui.Signal[string]{}, map[string]*ui.Signal[float64]{}, map[string]*ui.Signal[bool]{}}
	for id, v := range fields {
		switch v := v.(type) {
		case string:
			f.text[id] = ui.NewSignal(v)
		case float64:
			f.number[id] = ui.NewSignal(v)
		case bool:
			f.choice[id] = ui.NewSignal(v)
		}
	}
	return f
}
func (f uiFields) get(id string) any {
	if x := f.text[id]; x != nil {
		return x.Get()
	}
	if x := f.number[id]; x != nil {
		return x.Get()
	}
	if x := f.choice[id]; x != nil {
		return x.Get()
	}
	return nil
}
func (f uiFields) snapshot() map[string]any {
	out := map[string]any{}
	for id, v := range f.text {
		out[id] = v.Get()
	}
	for id, v := range f.number {
		out[id] = v.Get()
	}
	for id, v := range f.choice {
		out[id] = v.Get()
	}
	return out
}
func (f uiFields) reset(values map[string]any) {
	for id, v := range values {
		switch v := v.(type) {
		case string:
			f.text[id].Set(v)
		case float64:
			f.number[id].Set(v)
		case bool:
			f.choice[id].Set(v)
		}
	}
}
func (a *App) intelligentCard(t design.Tokens, messageID string, entry func() data.TimelineEntry) {
	convID := a.activeConv.Peek()
	ui.DynamicOn(func() int {
		if v := entry().IntelligentUI; v != nil {
			return v.Revision
		}
		return 0
	}, func(revision int) {
		surface := ui.Untrack(func() *intelligentui.Surface { return entry().IntelligentUI })
		if surface == nil {
			return
		}
		fields, err := intelligentui.Validate(surface.Spec)
		if err != nil {
			ui.Text("无法读取此生成式界面").Style(s.TextColor(t.TextMuted), s.FontSize(12))
			return
		}
		values := intelligentui.Initial(fields, surface.State)
		state := newUIFields(values)
		disabled := func() bool {
			c := a.activeConversation()
			return c == nil || c.ID != convID || c.Archived || a.editMessage.Get() != "" || a.handoffPending()
		}
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Radius(12), s.Background(t.Surface), s.Padding(14), s.Gap(10), s.BorderWidth(1), s.BorderColor(t.SurfaceHover)).Children(func() {
			if surface.Spec.Title != "" {
				ui.Text(surface.Spec.Title).Style(s.FontWeight(s.Semibold), s.FontSize(16), s.TextColor(t.TextPrimary))
			}
			reset := func() { state.reset(intelligentui.Initial(fields, nil)) }
			submit := func() {
				if disabled() {
					return
				}
				// Never send automatically, execute code or overwrite a draft.
				// Only currently visible fields are staged for user review.
				vals := ui.Untrack(state.snapshot)
				selected := visibleUIFields(surface.Spec.Root, vals)
				b, err := json.Marshal(selected)
				if err != nil || len(b) > intelligentui.MaxSpec {
					return
				}
				text := "生成式界面选择 (" + surface.ID + "): " + string(b)
				if old := a.draft.Peek(); old != "" {
					text = old + "\n\n" + text
				}
				a.draft.Set(text)
				a.savePreferences()
				a.pushToast("已将选择添加到输入框，请确认后发送", "ok")
			}
			renderIntelligentNode(t, surface.Spec.Root, state, disabled, submit, reset)
			if len(fields) > 0 {
				ui.Text("交互仅在本地生效，提交会将选择加入输入框，发送前可检查。").Style(s.TextColor(t.TextMuted), s.FontSize(10.5))
			}
		})
		if len(fields) > 0 {
			last := values
			c := ui.Current()
			var pending func()
			ui.OnCleanup(func() {
				if pending != nil {
					pending()
					pending = nil
					if !a.closed {
						a.saveLocal()
					}
				}
			})
			ui.WatchFunc(state.snapshot, func(next, _ map[string]any) {
				if reflect.DeepEqual(last, next) {
					return
				}
				for id, v := range next {
					if !intelligentui.Accepts(fields[id], v) {
						return
					}
				}
				last = next
				if a.persistUIFields(convID, messageID, surface.ID, revision, next) {
					if pending != nil {
						pending()
					}
					pending = c.After(240*time.Millisecond, func() {
						pending = nil
						if !a.closed {
							a.saveLocal()
						}
					})
				}
			}, func(a, b map[string]any) bool { return reflect.DeepEqual(a, b) })
		}
	})
}

func visibleUIFields(n intelligentui.Node, values map[string]any) map[string]any {
	out := map[string]any{}
	var visit func(intelligentui.Node)
	visit = func(node intelligentui.Node) {
		if node.When != nil && !reflect.DeepEqual(values[node.When.Bind], node.When.Equals) {
			return
		}
		if v, ok := values[node.ID]; ok && intelligentui.Accepts(node, v) {
			out[node.ID] = v
		}
		for _, c := range node.Children {
			visit(c)
		}
	}
	visit(n)
	return out
}
func (a *App) persistUIFields(convID, messageID, surfaceID string, rev int, state map[string]any) bool {
	if a.closed || a.activeConv.Peek() != convID {
		return false
	}
	c := a.convByID(convID)
	if c == nil || c.Archived {
		return false
	}
	for mi := range c.Messages {
		m := &c.Messages[mi]
		if m.ID != messageID || m.Turn == nil {
			continue
		}
		for i, e := range m.Turn.Entries {
			if e.IntelligentUI == nil || e.IntelligentUI.ID != surfaceID || e.IntelligentUI.Revision != rev {
				continue
			}
			if reflect.DeepEqual(e.IntelligentUI.State, state) {
				return false
			}
			next := *m.Turn
			next.Entries = slices.Clone(next.Entries)
			value := *e.IntelligentUI
			value.State = state
			next.Entries[i].IntelligentUI = &value
			// Snapshots may be saved in a worker; never mutate a published map.
			c.Messages = slices.Clone(c.Messages)
			c.Messages[mi].Turn = &next
			a.bump(a.convRev)
			return true
		}
	}
	return false
}

func uiTone(t design.Tokens, tone string) s.Color {
	switch tone {
	case "accent":
		return t.Accent
	case "success":
		return t.StatusOk
	case "warning":
		return t.StatusWarn
	case "danger":
		return t.StatusDanger
	default:
		return t.TextPrimary
	}
}
func nodeText(n intelligentui.Node, f uiFields) func() string {
	return func() string {
		if n.Calc != nil {
			if v, ok := intelligentui.Calculate(*n.Calc, f.get); ok {
				return n.Text + intelligentui.Display(v)
			}
			return n.Text + "—"
		}
		if n.Bind != "" {
			return n.Text + intelligentui.Display(f.get(n.Bind))
		}
		return n.Text
	}
}

func renderIntelligentNode(t design.Tokens, n intelligentui.Node, f uiFields, disabled func() bool, submit, reset func()) {
	if n.When != nil {
		cond := n.When
		n.When = nil
		ui.Show(func() bool { return reflect.DeepEqual(f.get(cond.Bind), cond.Equals) }, func() { renderIntelligentNode(t, n, f, disabled, submit, reset) })
		return
	}
	children := func() {
		for _, v := range n.Children {
			renderIntelligentNode(t, v, f, disabled, submit, reset)
		}
	}
	fg := uiTone(t, n.Tone)
	switch n.Type {
	case "column":
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(10)).Children(children)
	case "row":
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Align(s.Start)).Children(func() {
			for _, v := range n.Children {
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0)).Children(func() { renderIntelligentNode(t, v, f, disabled, submit, reset) })
			}
		})
	case "card":
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(t.SurfaceAlt), s.Radius(9), s.Padding(11), s.Gap(8)).Children(func() {
			if n.Title != "" {
				ui.Text(n.Title).Style(s.FontWeight(s.Semibold), s.FontSize(12.5), s.TextColor(t.TextSecondary))
			}
			children()
		})
	case "heading":
		ui.Text(n.Text).Style(s.TextColor(fg), s.FontWeight(s.Semibold), s.FontSize(17), s.MinWidth(0))
	case "text":
		ui.Text(nodeText(n, f)).Selectable().Style(s.TextColor(fg), s.FontSize(13), s.MinWidth(0))
	case "metric":
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(n.Label).Style(s.TextColor(t.TextSecondary), s.FontSize(11.5))
			ui.Text(nodeText(n, f)).Selectable().Style(s.TextColor(fg), s.FontSize(25), s.FontWeight(s.Semibold), s.MinWidth(0))
		})
	case "badge":
		ui.Text(n.Text).Style(s.AlignSelf(s.Start), s.Background(t.Sunken), s.TextColor(fg), s.Padding(3, 7), s.Radius(6), s.FontSize(11))
	case "divider":
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(t.SurfaceHover))
	case "table":
		intelligentTable(t, n)
	case "bar", "line":
		intelligentChart(t, n)
	case "input":
		ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.MinWidth(0)).Children(func() {
			ui.Text(n.Label).Style(formLabel(t))
			ui.TextInput(f.text[n.ID]).MaxLength(512).Label(n.Label).ReadOnly(disabled).Style(formInput(t))
		})
	case "select":
		ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.MinWidth(0)).Children(func() {
			ui.Text(n.Label).Style(formLabel(t))
			ui.Select(f.text[n.ID], n.Options).Label(n.Label).Disabled(disabled).Style(s.Width(s.Fill), s.MinWidth(0))
		})
	case "checkbox":
		ui.Checkbox(f.choice[n.ID], n.Label).Label(n.Label).Disabled(disabled)
	case "slider":
		ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
				ui.Text(n.Label).Style(formLabel(t))
				ui.Text(func() string { return intelligentui.Display(f.number[n.ID].Get()) }).Style(s.TextColor(t.Accent), s.FontSize(12))
			})
			ui.Slider(f.number[n.ID], n.Min, n.Max).Label(n.Label).Disabled(disabled).Style(s.Width(s.Fill))
		})
	case "button":
		action, variant := submit, BtnPrimary
		if n.Action == "reset" {
			action, variant = reset, BtnSoft
		}
		button(t, variant, BtnSM, action, func() { ui.Text(n.Label) }).Label(n.Label).Disabled(disabled).Style(s.AlignSelf(s.Start))
	}
}

func intelligentTable(t design.Tokens, n intelligentui.Node) {
	order := ui.NewSignal(0) // +/- 1-based column, zero = source order
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(1), s.Radius(8), s.Background(t.SurfaceHover)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(t.SurfaceAlt), s.Gap(1)).Children(func() {
			for i, name := range n.Headers {
				ui.ButtonBase().Label("排序 "+name).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Padding(7, 6), s.Hover(s.Background(t.SurfaceHover))).OnClick(func() {
					k := i + 1
					if order.Peek() == k {
						k = -k
					}
					order.Set(k)
				}).Children(func() {
					ui.Text(func() string {
						if order.Get() == i+1 {
							return name + " ↑"
						}
						if order.Get() == -(i + 1) {
							return name + " ↓"
						}
						return name
					}).Style(s.FontWeight(s.Semibold), s.FontSize(11), s.TextColor(t.TextSecondary), s.MinWidth(0))
				})
			}
		})
		ui.DynamicOn(order.Get, func(k int) {
			rows := slices.Clone(n.Rows)
			if k != 0 {
				asc := k > 0
				if k < 0 {
					k = -k
				}
				col := k - 1
				numeric := true
				for _, r := range rows {
					v, e := strconv.ParseFloat(r[col], 64)
					if e != nil || math.IsNaN(v) || math.IsInf(v, 0) {
						numeric = false
						break
					}
				}
				slices.SortStableFunc(rows, func(a, b []string) int {
					x, xe := strconv.ParseFloat(a[col], 64)
					y, ye := strconv.ParseFloat(b[col], 64)
					v := strings.Compare(a[col], b[col])
					if numeric && xe == nil && ye == nil {
						if x < y {
							v = -1
						} else if x > y {
							v = 1
						} else {
							v = 0
						}
					}
					if !asc {
						return -v
					}
					return v
				})
			}
			for r, row := range rows {
				bg := t.Surface
				if r%2 == 1 {
					bg = t.SurfaceAlt
				}
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(1), s.Background(bg)).Children(func() {
					for _, v := range row {
						ui.Text(v).Selectable().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.FontSize(12), s.Padding(7, 6), s.TextColor(t.TextPrimary))
					}
				})
			}
		})
	})
}
func intelligentChart(t design.Tokens, n intelligentui.Node) {
	colors := []s.Color{t.Accent, t.StatusOk, t.StatusWarn, t.StatusDanger}
	lo, hi := 0.0, 0.0
	for _, ser := range n.Series {
		for _, v := range ser.Values {
			lo = min(lo, v)
			hi = max(hi, v)
		}
	}
	if lo == hi {
		hi = 1
	}
	y := chart.NewLinear(lo, hi).Nice(4)
	x := chart.NewBand(n.Labels...).Padding(.22, .08)
	axis := x.Ticks()
	// Avoid overlapping a long sequence of category labels.
	if len(axis) > 8 {
		filtered := make([]chart.Tick, 0, 8)
		step := (len(axis) + 6) / 7
		for i, tick := range axis {
			if i%step == 0 || i == len(axis)-1 {
				filtered = append(filtered, tick)
			}
		}
		axis = filtered
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8)).Children(func() {
		if n.Title != "" {
			ui.Text(n.Title).Style(s.FontWeight(s.Semibold), s.FontSize(12.5))
		}
		chart.Plot(chart.Axes{Left: y.Ticks(4), Bottom: axis, Gap: 6, Label: func(_ chart.Side, tick chart.Tick) {
			label := []rune(tick.Label)
			if len(label) > 12 {
				label = append(label[:11], '…')
			}
			ui.Text(string(label)).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.NoWrap(true), s.NoShrink(true)).Tooltip(tick.Label)
		}}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range y.Ticks(4) {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, t.SurfaceHover)
				}
				if n.Type == "line" {
					for j, ser := range n.Series {
						xs, ys := make([]float32, len(n.Labels)), make([]float32, len(n.Labels))
						for i, v := range ser.Values {
							xs[i], ys[i] = x.At(i), y.At(v)
						}
						p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, colors[j])
					}
				}
			})
			if n.Type == "bar" {
				for j, ser := range n.Series {
					for i, value := range ser.Values {
						slot := x.Band(i)
						w := (slot.Hi - slot.Lo) / float32(len(n.Series))
						left := slot.Lo + float32(j)*w
						mark := chart.Rect(chart.Span{Lo: left, Hi: left + w*.9}, y.Span(min(0, value), max(0, value)))
						label := fmt.Sprintf("%s · %s: %g", n.Labels[i], ser.Name, value)
						mark.Style(s.Background(colors[j]), s.Radius(3)).Label(label).Tooltip(label)
					}
				}
			}
		}).Style(s.Width(s.Fill), s.Height(175), s.MinWidth(0))
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			for i, ser := range n.Series {
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Background(colors[i]), s.Radius(2))
					ui.Text(ser.Name).Style(s.FontSize(10.5), s.TextColor(t.TextSecondary), s.SingleLine(true), s.MinWidth(0))
				})
			}
		})
	})
}
