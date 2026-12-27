package notify

import (
	"fmt"
	"strings"

	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	// longestList is how many devices one message names. Discord shows at most this many fields at once, and 2000 characters.
	longestList  = 10
	longestName  = 60 // characters, so that ten devices fit
	longestValue = 200
	longestTitle = 250 // Discord's limit is 256
)

// Kind is Apprise's type of a message. It decides the colour in services that have one, such as Discord.
type Kind string

// The kinds.
const (
	Info    Kind = "info"
	Success Kind = "success"
	Warning Kind = "warning"
	Failure Kind = "failure"
)

// Message is a notification. All but Text is made harmless here, as names, DNS names and vendors are untrusted.
type Message struct {
	Kind  Kind
	Title string
	Text  string // may be empty
	Items []Item
	Path  string // the page in the app to link to. Empty: the first one
}

// Item is a device or network that a message is about.
type Item struct {
	Name    string
	Details []Detail
}

// Detail is a line about an item. One without a value is left out.
type Detail struct {
	Label, Value string
	Path         string // the page in the app that the value links to. May be empty
}

// body writes Markdown: a heading and a list for each item. Apprise makes the headings the fields of a Discord embed, with the
// lists shown as they are written. So nothing may be escaped with a backslash, and every link must come before the first heading.
func (m Message) body(appURL string) string {
	var intro []string
	if m.Text != "" {
		intro = append(intro, m.Text)
	}
	items := m.Items
	if len(items) > longestList {
		items = items[:longestList]
		intro = append(intro, fmt.Sprintf("These are the first %d.", longestList))
	}
	if appURL != "" {
		intro = append(intro, fmt.Sprintf("[Open LANCensus](%s%s)", appURL, m.Path))
		if links := linksOf(items, appURL); len(links) > 0 {
			intro = append(intro, strings.Join(links, "\n"))
		}
	}
	var parts []string
	if len(intro) > 0 {
		parts = append(parts, strings.Join(intro, "\n\n"))
	}
	for _, item := range items {
		lines := []string{"### " + plain(item.Name, longestName)}
		for _, d := range item.Details {
			if d.Value != "" {
				lines = append(lines, "- "+d.Label+": "+plain(d.Value, longestValue))
			}
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	if len(parts) == 0 {
		return plain(m.Title, longestTitle) // Apprise refuses a message without a body
	}
	return strings.Join(parts, "\n\n")
}

// linksOf lists the details that have a page of their own, with their item's name unless that is the same.
func linksOf(items []Item, appURL string) []string {
	var links []string
	for _, item := range items {
		for _, d := range item.Details {
			if d.Path == "" || d.Value == "" {
				continue
			}
			link := fmt.Sprintf("[%s](%s%s)", plain(d.Value, longestValue), appURL, d.Path)
			if item.Name != d.Value {
				link = plain(item.Name, longestName) + ": " + link
			}
			links = append(links, "- "+link)
		}
	}
	return links
}

// harmless replaces what could make a link, a tag or code in Markdown, or mention everybody in a chat.
var harmless = strings.NewReplacer("`", "'", "<", "‹", ">", "›", "[", "(", "]", ")", "*", "·", "\\", "/", "@", "@\u200b")

// plain is the way out of all text in a notification that the app didn't write.
func plain(text string, longest int) string {
	text = strings.Join(strings.Fields(untrusted.Readable(text)), " ") // also line breaks, which would start another line of the message
	if short := []rune(text); len(short) > longest {
		text = string(short[:longest-1]) + "…"
	}
	return harmless.Replace(text)
}
