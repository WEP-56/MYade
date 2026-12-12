package agent

import (
	"maps"
	"strings"
)

// ModelTokens partitions a single Recorded snapshot. The empty key is the
// unassigned portion; it must never be backfilled from the current composer.
type ModelTokens map[string]TurnTokens

func modelName(name string) string {
	name = strings.TrimSpace(name)
	if strings.EqualFold(name, "default") || strings.EqualFold(name, "auto") || strings.EqualFold(name, "unknown") || name == "<synthetic>" {
		return ""
	}
	return name
}

func oneModel(name string, count TurnTokens) ModelTokens {
	if count.Total <= 0 {
		return nil
	}
	return ModelTokens{modelName(name): count}
}

// Return an immutable snapshot; queued UI callbacks can still hold earlier maps.
func (m ModelTokens) appendCall(name string, n TurnTokens) ModelTokens {
	if n.Total <= 0 {
		return m
	}
	if m == nil {
		return oneModel(name, n)
	}
	next := maps.Clone(m)
	name = modelName(name)
	v := next[name]
	v.Split = (v.Total == 0 || v.Split) && n.Split
	v.Total += n.Total
	v.Input += n.Input
	v.Output += n.Output
	next[name] = v
	return next
}
func (m ModelTokens) sum() TurnTokens {
	var n TurnTokens
	for _, v := range m {
		n.Split = (n.Total == 0 || n.Split) && v.Split
		n.Total += v.Total
		n.Input += v.Input
		n.Output += v.Output
	}
	return n
}

// SDK result.modelUsage is cumulative across results of one streaming Query.
// It includes auxiliary calls omitted by result.usage. A steer can deliver
// multiple results with one prompt ID: keep its starting baseline fixed.
type claudeMeter struct {
	prompt       string
	base, latest ModelTokens
	gap, skip    bool
}

func (m *claudeMeter) read(id string, cumulative ModelTokens, main TurnTokens) (TurnTokens, ModelTokens) {
	if id == "" {
		return main, nil
	}
	if id != m.prompt {
		m.prompt, m.base, m.skip = id, m.latest, m.gap
	}
	m.gap = len(cumulative) == 0
	if m.gap {
		return main, nil
	}
	// A reset or a truncated snapshot cannot be a baseline for the next
	// result. Prefer the per-result fallback until the stream stabilizes.
	for key, previous := range m.latest {
		current, ok := cumulative[key]
		if !ok || current.Input < previous.Input || current.Output < previous.Output {
			m.gap = true
			return main, nil
		}
	}
	m.latest = cumulative
	if m.skip {
		return main, nil
	}
	out := ModelTokens{}
	for key, v := range cumulative {
		prev := m.base[key]
		input, output := v.Input-prev.Input, v.Output-prev.Output
		if input < 0 || output < 0 {
			return main, nil
		}
		if input+output > 0 {
			out = out.appendCall(key, TurnTokens{Input: input, Output: output, Total: input + output, Split: true})
		}
	}
	total := out.sum()
	if total.Total < main.Total {
		// A partial SDK report is not an additional source of usage.
		m.gap = true
		return main, nil
	}
	return total, out
}
