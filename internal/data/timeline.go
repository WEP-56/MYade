package data

// Turn is the presentation snapshot for a single agent run. Its entries are
// ordered by the host; the frontend never branches on provider method names.
type Turn struct {
	SteerReady     bool   `json:"-"`
	SendingSteer   string `json:"-"`
	Stopping       bool   `json:"-"`
	Status         string `json:"-"`
	State          TurnState
	ElapsedSeconds int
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
	EntryText     EntryKind = "text"
	EntryActivity EntryKind = "activity"
	EntryNotice   EntryKind = "notice"
	EntryApproval EntryKind = "approval"
	EntryQuestion EntryKind = "question"
	EntryCard     EntryKind = "card"
	EntrySteer    EntryKind = "steer"
)

type ActivityKind string

const (
	ActivityRead    ActivityKind = "read"
	ActivityCommand ActivityKind = "command"
	ActivitySearch  ActivityKind = "search"
	ActivityEdit    ActivityKind = "edit"
	ActivityImage   ActivityKind = "image"
	ActivityThought ActivityKind = "thought"
	ActivityPlan    ActivityKind = "plan"
)

type TimelineChoice struct{ ID, Label string }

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
	ID             string
	Kind           EntryKind
	Title, Text    string
	Timestamp      string `json:",omitempty"`
	Activity       ActivityKind
	ActivityStatus string
	Request        RequestState
	Choices        []TimelineChoice // A question without choices accepts a free-text response.
	FollowUp       string           `json:"-"`
	FreeText       bool             `json:"-"`
	MultiSelect    bool             `json:"-"`
	Secret         bool             `json:"-"`
	NonBlocking    bool             `json:"-"`
	Placeholder    string           `json:"-"`
	Prefill        string           `json:"-"`
	Multiline      bool             `json:"-"`
	Answer         string
	JumpTo         string
}
