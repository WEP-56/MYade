package app

import (
	"slices"
	"time"

	"myade/internal/agent"
	"myade/internal/data"
)

// Called exactly once when a live attempt settles. Edits and retries expend
// their own usage; forks copy display messages, not these records.
func (a *App) recordUsage(c *data.Conversation, provider string, started time.Time, tokens agent.TurnTokens, models agent.ModelTokens) {
	day := started.Format(time.DateOnly)
	// A queued local save may still own the prior slice.
	records := slices.Clone(c.Usage)
	i := len(records) - 1
	for i >= 0 && records[i].Date == day && records[i].AgentID != provider {
		i--
	}
	if i < 0 || records[i].Date != day || records[i].AgentID != provider {
		i = len(records)
		records = append(records, data.UsageDay{Date: day, AgentID: provider})
	}
	r := &records[i]
	r.Models = appendModels(*r, tokens, models)
	r.Turns++
	if tokens.Total > 0 {
		r.Reported++
		r.Tokens += tokens.Total
		if tokens.Split {
			r.Split++
			r.Input += tokens.Input
			r.Output += tokens.Output
		}
	}
	c.Usage = records
	a.bump(a.usageRev)
}

type usageBucket struct {
	from, to time.Time
	total    int64
	values   []int64
}
type usageSummary struct {
	models      []modelRow
	agents      []data.UsageDay
	totals      data.UsageDay
	chats, span int
	series      []usageBucket
	peak        int64
}

func addUsage(to *data.UsageDay, r data.UsageDay) {
	to.Turns += r.Turns
	to.Reported += r.Reported
	to.Split += r.Split
	to.Tokens += r.Tokens
	to.Input += r.Input
	to.Output += r.Output
}

// Convert local calendar dates to UTC midnights for day arithmetic unaffected
// by daylight saving. No message parsing or per-token updates on the chat path.
func summarizeUsage(convs []data.Conversation, provider string, days int, now time.Time) usageSummary {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	end := today.Format(time.DateOnly)
	begin := ""
	if days > 0 {
		begin = today.AddDate(0, 0, 1-days).Format(time.DateOnly)
	}
	s := usageSummary{span: 1}
	index := make(map[string]int)
	register := func(id string) int {
		if i, ok := index[id]; ok {
			return i
		}
		i := len(s.agents)
		index[id] = i
		s.agents = append(s.agents, data.UsageDay{AgentID: id})
		return i
	}
	for _, ag := range data.Agents {
		if provider == "" || ag.ID == provider {
			register(ag.ID)
		}
	}
	models := modelTotals{}
	byDay := map[string]map[int]int64{}
	first := end
	for i := range convs {
		counted := false
		for _, r := range convs[i].Usage {
			if r.Date < begin || r.Date > end || r.Turns <= 0 || (provider != "" && r.AgentID != provider) {
				continue
			}
			if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
				continue
			}
			idx := register(r.AgentID)
			addUsage(&s.agents[idx], r)
			addUsage(&s.totals, r)
			models.collect(r)
			if !counted {
				s.chats++
				counted = true
			}
			first = min(first, r.Date)
			if r.Tokens > 0 {
				if byDay[r.Date] == nil {
					byDay[r.Date] = map[int]int64{}
				}
				byDay[r.Date][idx] += r.Tokens
			}
		}
	}
	s.models = models.sorted()
	if s.totals.Tokens == 0 {
		return s
	}
	if days == 0 {
		start, _ := time.Parse(time.DateOnly, first)
		days = int((today.Unix()-start.Unix())/86400) + 1
	}
	// Keep the all-time chart bounded even for years of local history.
	s.span = (days + 29) / 30
	start := today.AddDate(0, 0, 1-days)
	for i := 0; i < days; i += s.span {
		s.series = append(s.series, usageBucket{from: start.AddDate(0, 0, i), to: start.AddDate(0, 0, min(days, i+s.span)-1), values: make([]int64, len(s.agents))})
	}
	for day, values := range byDay {
		at, _ := time.Parse(time.DateOnly, day)
		b := &s.series[int((at.Unix()-start.Unix())/86400)/s.span]
		for i, value := range values {
			b.total += value
			b.values[i] += value
		}
		s.peak = max(s.peak, b.total)
	}
	return s
}
