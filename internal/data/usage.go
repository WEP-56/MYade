package data

// UsageDay belongs to the conversation that actually issued the prompts.
// It is independent of editable/replayable messages and contains no content.
type UsageDay struct {
	Date, AgentID          string
	Turns, Reported, Split int
	Tokens, Input, Output  int64
}
