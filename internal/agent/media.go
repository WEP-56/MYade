package agent

// Media is one transient agent output, emitted separately from text and tool
// activity. The ID is stable within a turn. Exactly one of Data, Path or Error
// is set. Never serialize the provider payload into history, prompts or logs.
//
// Data is untrusted decoded transport bytes, not a validated file. Path is
// exclusively Codex's savedPath hint and must be verified against the native
// ThreadID and authorized generation roots before reading. A provider fileId
// is not a local path. Error is safe to display as an unavailable output.
type Media struct {
	ID, Kind, MIME string
	ThreadID       string `json:"-"`
	Path           string `json:"-"`
	Data           []byte `json:"-"`
	Error          string
}

const (
	MaxOutputImageBytes = 16 << 20
	MaxOutputVideoBytes = 32 << 20
	MaxTurnOutputBytes  = 48 << 20
)
