package agent

// TurnTokens is the latest measured total for THIS prompt, not the current
// context size or a session counter. A later report replaces the earlier one.
// Split is false when the provider supplied a total but no reliable breakdown.
type TurnTokens struct {
	Total, Input, Output int64
	Split                bool
}

func tokenReading(total int64, input, output *int64) TurnTokens {
	t := TurnTokens{Total: total}
	if input != nil && output != nil && *input >= 0 && *output >= 0 && *input+*output > 0 {
		t.Input, t.Output, t.Split = *input, *output, true
	}
	return t
}

// Codex and Pi start fresh threads and report cumulative counters. Hold the
// baseline fixed across streaming snapshots. After a missing report, skip the
// next ambiguous delta instead of charging multiple turns to the latest day.
type tokenMeter struct {
	base, latest  TurnTokens
	missing, skip bool
}

func (m *tokenMeter) begin() {
	m.base, m.skip, m.missing = m.latest, m.missing, true
}

func (m *tokenMeter) read(now TurnTokens) TurnTokens {
	// Within a live connection there is no reset signal. A delayed lower
	// sample must not move the next turn's baseline back.
	if now.Total <= 0 || now.Total < m.latest.Total {
		return TurnTokens{}
	}
	m.latest, m.missing = now, false
	if m.skip || now.Total <= m.base.Total {
		return TurnTokens{}
	}
	got := TurnTokens{Total: now.Total - m.base.Total}
	if now.Split && (m.base.Total == 0 || m.base.Split) && now.Input >= m.base.Input && now.Output >= m.base.Output {
		got.Input, got.Output = now.Input-m.base.Input, now.Output-m.base.Output
		got.Split = got.Input+got.Output > 0
	}
	return got
}
