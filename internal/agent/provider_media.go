package agent

// Like Paseo's splitPiToolResultImages / splitClaudeToolResultImages and
// OpenCode v2 splitToolContent, keep binary blocks out of activity text.
// MYade has a first-class attachment event rather than re-parsing Markdown.
func (b *mediaBatch) emitToolMedia(emit Sink, provider, callID string, index int, kind, mime, data string) {
	if callID == "" || len(callID) > 4096 || kind == "" || b.full {
		return
	}
	id := mediaID(provider, callID, index)
	if b.seen[id] {
		return
	}
	m := inlineMedia(id, kind, mime, data)
	if b.add(m) {
		emit(Event{Media: m})
	}
}
