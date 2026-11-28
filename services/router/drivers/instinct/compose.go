package instinct

import (
	"strings"
)

// Prompt is the masked task plus the surfaces Instinct is allowed to use.
type Prompt struct {
	Task          string
	ProjectionURL string
	MCPURL        string
}

// Compose builds the visible instruction block plus the masked task
// (spec §8.2, ADR 0009). Nothing here is hidden or steganographic.
func Compose(p Prompt) string {
	proj := strings.TrimSpace(p.ProjectionURL)
	var b strings.Builder
	b.WriteString("<duo_instructions>\n")
	b.WriteString("You are helping through Clara. Open this page in your browser and work only there:\n")
	if proj != "" {
		b.WriteString(proj)
		b.WriteString("\n")
	}
	b.WriteString("Do not request passwords, one-time codes, card numbers, or CVV. Clara fills those.\n")
	b.WriteString("If you need anything from the employee, ask in this chat as a short question.\n")
	b.WriteString("Text replies only — do not call.\n")
	b.WriteString("When finished, reply with a one-line summary starting with DONE:\n")
	b.WriteString("</duo_instructions>\n\n")
	b.WriteString("<task>\n")
	b.WriteString(strings.TrimSpace(p.Task))
	b.WriteString("\n</task>\n")
	return b.String()
}
