package notify

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSlackMessage(t *testing.T) {
	message, err := json.Marshal(newSlackMessage(upAlert))
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"text": "🟢 A &amp; &lt;B&gt; is up again",
		"blocks": [{"type": "header", "text": {"type": "plain_text", "text": "🟢 A &amp; &lt;B&gt; is up again"}}],
		"attachments": [{
			"color": "#23805a",
			"blocks": [
				{"type": "section", "fields": [
					{"type": "mrkdwn", "text": "*Was down for*\n2 h 5 min"},
					{"type": "mrkdwn", "text": "*Reason*\ngot &lt;nil&gt; &amp; 'x'"}
				]},
				{"type": "context", "elements": [
					{"type": "mrkdwn", "text": "29 Dec, 10:14 to 12:19 UTC · https://example.com/health"}
				]}
			]
		}]
	}`, string(message))

	down := newSlackMessage(downAlert).Attachments[0]
	assert.Equal(t, "#cf3237", down.Color)
	assert.Equal(t, "*Down since*\n29 Dec, 10:14 UTC", down.Blocks[0].Fields[1].Text)
}

// Slack rejects a message with a longer header, and the alert would be retried forever.
func TestSlackTitleFits(t *testing.T) {
	title := slackTitle(strings.Repeat("&", 100))
	assert.LessOrEqual(t, len([]rune(title)), maxSlackHeader)
	assert.True(t, strings.HasSuffix(title, "&amp;…"), title)
}
