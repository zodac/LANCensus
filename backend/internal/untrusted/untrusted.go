// Package untrusted is the one way in and the one way out for text that a stranger may have written.
//
// In: whatever reads text from the network returns it as a Text, which nothing can store, log or show. Only Host, Line and Lines make a string of
// it, and they clean it first. Out: whatever answers the API or sends a notification passes its text through Readable, wherever that came from.
package untrusted

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/zodac/LANCensus/internal/config"
)

// Longest is the most characters that Host and Line return.
const Longest = config.LongestLabel

var host = regexp.MustCompile(`^[\w-]+(\.[\w-]+)*$`)

// Text is what a stranger wrote, as it came.
type Text struct {
	raw string
}

// New marks a text as untrusted.
func New(raw string) Text { return Text{raw} }

// String never shows the text, so that it can't reach a log or a message by accident.
func (Text) String() string { return "(untrusted text)" }

// UnmarshalJSON lets an answer from another server be read as untrusted from the start.
func (t *Text) UnmarshalJSON(content []byte) error { return json.Unmarshal(content, &t.raw) }

// Host returns the text if it is the name of a host, and otherwise nothing, as a part of a wrong name would be another name.
func (t Text) Host() string {
	if name := strings.TrimSpace(Readable(t.raw)); IsHost(name) && len(name) <= Longest {
		return name
	}
	return ""
}

// Line returns the text as one line, cut short if it is too long.
func (t Text) Line() string {
	line := strings.Join(strings.Fields(Readable(t.raw)), " ")
	if short := []rune(line); len(short) > Longest {
		return string(short[:Longest-1]) + "…"
	}
	return line
}

// Lines returns a longer text with its lines, cut short after so many characters.
func (t Text) Lines(longest int) string {
	text := strings.TrimSpace(Readable(t.raw))
	if short := []rune(text); len(short) > longest {
		return string(short[:longest-1]) + "…"
	}
	return text
}

// IsHost tells whether a name could be a host's, and so be a link.
func IsHost(name string) bool { return host.MatchString(name) }
