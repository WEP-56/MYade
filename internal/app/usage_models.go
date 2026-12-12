package app

import (
	"cmp"
	"slices"
	"strings"

	"myade/internal/agent"
	"myade/internal/data"
)

type usageModelKey struct {
	agent, model string
	legacy       bool
}

type modelRow struct {
	agent string
	data.ModelUsage
}

func (m modelRow) name() string {
	if m.Legacy {
		return "旧版未记录模型"
	}
	if m.ID == "" {
		return "模型未上报"
	}
	return m.ID
}

func (m *modelRow) add(v data.ModelUsage) {
	m.Tokens += v.Tokens
	m.Input += v.Input
	m.Output += v.Output
	m.Split = m.Split || v.Split
}

type modelTotals map[usageModelKey]modelRow

func (rows modelTotals) add(id string, v data.ModelUsage) {
	key := usageModelKey{id, v.ID, v.Legacy}
	row := rows[key]
	row.agent, row.ID, row.Legacy = id, v.ID, v.Legacy
	row.add(v)
	rows[key] = row
}

func (rows modelTotals) collect(day data.UsageDay) {
	if len(day.Models) == 0 && day.Turns > 0 {
		// R9 identified only the agent. A new turn on the same day must not
		// silently assign that earlier usage to its own model.
		rows.add(day.AgentID, data.ModelUsage{Legacy: true, Tokens: day.Tokens, Input: day.Input, Output: day.Output, Split: day.Split > 0})
	}
	for _, m := range day.Models {
		rows.add(day.AgentID, m)
	}
}
func (rows modelTotals) sorted() []modelRow {
	all := make([]modelRow, 0, len(rows))
	for _, m := range rows {
		all = append(all, m)
	}
	slices.SortFunc(all, func(a, b modelRow) int {
		return cmp.Or(cmp.Compare(b.Tokens, a.Tokens), cmp.Compare(a.agent, b.agent), cmp.Compare(a.name(), b.name()))
	})
	return all
}

// The aggregate already accounts for all models. Keep named portions only
// when they fit, and retain the exact remainder as unassigned.
func appendModels(day data.UsageDay, total agent.TurnTokens, models agent.ModelTokens) []data.ModelUsage {
	rows := modelTotals{}
	rows.collect(day)
	rest := total
	for _, n := range models {
		if n.Total < 0 || n.Total > rest.Total || n.Input < 0 || n.Output < 0 || (total.Split && (n.Input > rest.Input || n.Output > rest.Output)) {
			models = nil
			rest = total
			break
		}
		rest.Total -= n.Total
		rest.Input -= n.Input
		rest.Output -= n.Output
	}
	for id, n := range models {
		if n.Total <= 0 {
			continue
		}
		id = strings.TrimSpace(id)
		if strings.EqualFold(id, "default") || strings.EqualFold(id, "auto") {
			id = ""
		}
		rows.add(day.AgentID, data.ModelUsage{ID: id, Tokens: n.Total, Input: n.Input, Output: n.Output, Split: n.Split})
	}
	if rest.Total > 0 || total.Total == 0 {
		rows.add(day.AgentID, data.ModelUsage{Tokens: rest.Total, Input: max(0, rest.Input), Output: max(0, rest.Output), Split: rest.Split && rest.Input+rest.Output > 0})
	}
	out := make([]data.ModelUsage, 0, len(rows))
	for _, m := range rows.sorted() {
		out = append(out, m.ModelUsage)
	}
	return out
}
