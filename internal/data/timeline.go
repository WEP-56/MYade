package data

import (
	"myade/internal/intelligentui"
	"myade/internal/workspace"
	"time"
)

// Turn is the presentation snapshot for a single agent run. Its entries are
// ordered by the host; the frontend never branches on provider method names.
type Turn struct {
	StartedAt      time.Time `json:"-"`
	SteerReady     bool      `json:"-"`
	SendingSteer   string    `json:"-"`
	Stopping       bool      `json:"-"`
	Status         string    `json:"-"`
	State          TurnState
	ElapsedSeconds int
	TotalTokens    int64 `json:",omitempty"`
	ContextUsed    int64 `json:",omitempty"`
	ContextWindow  int64 `json:",omitempty"`
	Entries        []TimelineEntry
}

type TurnState string

const (
	TurnRunning TurnState = "running"
	TurnDone    TurnState = "done"
	TurnStopped TurnState = "stopped"
	TurnFailed  TurnState = "failed"
)

type EntryKind string

const (
	EntryMedia         EntryKind = "media"
	EntryText          EntryKind = "text"
	EntryActivity      EntryKind = "activity"
	EntryNotice        EntryKind = "notice"
	EntryApproval      EntryKind = "approval"
	EntryQuestion      EntryKind = "question"
	EntryCard          EntryKind = "card"
	EntryIntelligentUI EntryKind = "intelligent_ui"
	EntrySteer         EntryKind = "steer"
)

type ActivityKind string

const (
	ActivityRead     ActivityKind = "read"
	ActivityCommand  ActivityKind = "command"
	ActivitySearch   ActivityKind = "search"
	ActivityEdit     ActivityKind = "edit"
	ActivityImage    ActivityKind = "image"
	ActivityImageGen ActivityKind = "imageGeneration"
	ActivityThought  ActivityKind = "thought"
	ActivityPlan     ActivityKind = "plan"
)

type TimelineChoice struct {
	ID, Label string
	Allow     bool `json:",omitempty"`
}

// Card details are display-only. Actions belong to a real request or a
// same-turn anchor, never to the text of a card.
type CardDetail struct {
	Diff     *workspace.TurnDiff `json:",omitempty"`
	Kind     string
	Subtitle string     `json:",omitempty"`
	Items    []CardItem `json:",omitempty"`
}
type CardItem struct {
	Label, Value string
	Target       string `json:",omitempty"`
}

type RequestState string

const (
	RequestPending  RequestState = "pending"
	RequestSending  RequestState = "sending"
	RequestAnswered RequestState = "answered"
	RequestExpired  RequestState = "expired"
)

// Display text is never a command or a navigation destination. JumpTo is an
// entry ID within this turn, and request choices carry opaque IDs.
type TimelineEntry struct {
	Media                 *Attachment            `json:",omitempty"` // Output only; never a prompt attachment.
	IntelligentUI         *intelligentui.Surface `json:",omitempty"`
	Card                  *CardDetail            `json:",omitempty"`
	PreviewTarget         string                 `json:",omitempty"`
	StartedAt             time.Time              `json:"-"`
	DurationMS            int64                  `json:",omitempty"`
	ID                    string
	Kind                  EntryKind
	Title, Text           string
	ToolInput, ToolOutput string `json:"-"`
	Timestamp             string `json:",omitempty"`
	Activity              ActivityKind
	ActivityStatus        string
	Request               RequestState
	Choices               []TimelineChoice // A question without choices accepts a free-text response.
	FollowUp              string           `json:"-"`
	FreeText              bool             `json:"-"`
	MultiSelect           bool             `json:"-"`
	Secret                bool             `json:"-"`
	NonBlocking           bool             `json:"-"`
	Placeholder           string           `json:"-"`
	Prefill               string           `json:"-"`
	Multiline             bool             `json:"-"`
	Answer                string
	JumpTo                string
	Attachments           []Attachment `json:",omitempty"` // User steer references, never the encoded image bytes.
}
