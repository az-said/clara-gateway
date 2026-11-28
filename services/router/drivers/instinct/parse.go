package instinct

import "strings"

// Kind is the normalized Instinct reply class (spec §8.2).
// Phrasing is heuristic until Q1 spike results land in docs/spikes/instinct-feasibility.md.
type Kind int

const (
	KindProgress Kind = iota
	KindQuestion
	KindFinal
	KindCancel
)

func (k Kind) String() string {
	switch k {
	case KindQuestion:
		return "question"
	case KindFinal:
		return "final"
	case KindCancel:
		return "cancel"
	default:
		return "progress"
	}
}

// Classify maps an Instinct text reply onto AgentEvent kinds.
func Classify(text string) Kind {
	t := strings.TrimSpace(text)
	low := strings.ToLower(t)
	if low == "" {
		return KindProgress
	}
	if strings.HasPrefix(low, "done:") || strings.HasPrefix(low, "done ") {
		return KindFinal
	}
	if strings.Contains(low, "never mind") || strings.HasPrefix(low, "stop") ||
		strings.HasPrefix(low, "cancel") || strings.Contains(low, "i'll stop") {
		return KindCancel
	}
	if strings.Contains(t, "?") || strings.Contains(low, "could you") ||
		strings.Contains(low, "please provide") || strings.Contains(low, "what is the") ||
		strings.Contains(low, "need the password") || strings.Contains(low, "one-time") {
		return KindQuestion
	}
	if (strings.Contains(low, "booked") || strings.Contains(low, "confirmation")) &&
		(strings.Contains(low, "pnr") || strings.Contains(low, "confirmation") || strings.Contains(low, "done")) {
		return KindFinal
	}
	return KindProgress
}
