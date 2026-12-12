package data

// UsageDay belongs to the conversation that actually issued the prompts.
// It is independent of editable/replayable messages and contains no content.
type UsageDay struct {
	Models                 []ModelUsage `json:",omitempty"`
	Date, AgentID          string
	Turns, Reported, Split int
	Tokens, Input, Output  int64
}

// ModelUsage is a partition of a day, not another source of usage.
// Legacy separates pre-model totals from new measurements lacking a name.
type ModelUsage struct {
	ID                    string
	Legacy                bool `json:",omitempty"`
	Tokens, Input, Output int64
	Split                 bool
}
