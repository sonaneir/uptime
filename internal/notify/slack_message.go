package notify

import "unicode/utf8"

// slackMessage is a header and a block of details with a coloured line on its left.
type slackMessage struct {
	Text        string            `json:"text"` // shown in notifications
	Blocks      []slackBlock      `json:"blocks"`
	Attachments []slackAttachment `json:"attachments"`
}

type slackAttachment struct {
	Color  string       `json:"color"`
	Blocks []slackBlock `json:"blocks"`
}

type slackBlock struct {
	Type     string      `json:"type"`
	Text     *slackText  `json:"text,omitempty"`
	Fields   []slackText `json:"fields,omitempty"`
	Elements []slackText `json:"elements,omitempty"`
}

type slackText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func newSlackMessage(a Alert) slackMessage {
	title := slackTitle(a.Title())

	color, details := "#cf3237", []slackText{slackField("Reason", a.Reason), slackField("Down since", a.Period())}
	footer := a.Target
	if !a.Down {
		color, details = "#23805a", []slackText{slackField("Was down for", a.Downtime()), slackField("Reason", a.Reason)}
		footer = a.Period() + " · " + a.Target
	}

	return slackMessage{
		Text:   title,
		Blocks: []slackBlock{{Type: "header", Text: &slackText{Type: "plain_text", Text: title}}},
		Attachments: []slackAttachment{{
			Color: color,
			Blocks: []slackBlock{
				{Type: "section", Fields: details},
				{Type: "context", Elements: []slackText{{Type: "mrkdwn", Text: slackEscaper.Replace(footer)}}},
			},
		}},
	}
}

func slackField(name, value string) slackText {
	return slackText{Type: "mrkdwn", Text: "*" + name + "*\n" + slackEscaper.Replace(value)}
}

// slackTitle escapes the title. Escaping makes it longer, so it is cut until it fits into a header.
func slackTitle(title string) string {
	for limit := utf8.RuneCountInString(title); ; limit-- {
		if text := slackEscaper.Replace(shorten(title, limit)); utf8.RuneCountInString(text) <= maxSlackHeader {
			return text
		}
	}
}
