package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type SlackClient struct {
	baseURL string
	token   string
	client  *http.Client
}

func NewSlackClient(token string) *SlackClient {
	return &SlackClient{
		baseURL: "https://slack.com",
		token:   token,
		// GCP Monitoring expects a webhook response within a few seconds;
		// stay well under that so the delivery is not retried as a failure.
		client: &http.Client{Timeout: 4 * time.Second},
	}
}

func (c *SlackClient) PostMessage(ctx context.Context, channel, text, iconEmoji string) error {
	payload := map[string]any{
		"channel":      channel,
		"text":         text,
		"unfurl_links": false,
	}
	if iconEmoji != "" {
		payload["icon_emoji"] = iconEmoji
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling slack request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/chat.postMessage", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building slack request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("calling slack: %w", err)
	}
	defer resp.Body.Close()

	// chat.postMessage reports errors in the body even with a 200 status.
	var result struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decoding slack response (status %s): %w", resp.Status, err)
	}
	if !result.OK {
		return fmt.Errorf("slack: %s", result.Error)
	}
	return nil
}

// Slack mrkdwn uses <url|text> instead of markdown's [text](url).
var markdownLink = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)

func toMrkdwn(s string) string {
	return markdownLink.ReplaceAllString(s, "<$2|$1>")
}

func stateEmoji(state string) string {
	switch state {
	case "open":
		return ":red_circle:"
	case "acknowledged":
		return ":eyes:"
	case "closed":
		return ":white_check_mark:"
	default:
		return ":white_circle:"
	}
}

// Tenant identity comes from the alert policy's user_labels; Slack custom
// emoji are named after tenants by convention (:nav:, :ssb:, ...).
func tenantEmoji(p Payload) string {
	if tenant := p.Incident.PolicyUserLabels["tenant"]; tenant != "" {
		return ":" + tenant + ":"
	}
	return ""
}

func formatMessage(p Payload) string {
	header := p.Incident.Documentation.Subject
	if header == "" {
		header = p.Incident.Summary
	}
	if header == "" {
		header = p.Incident.PolicyName
	}

	if tenant := p.Incident.PolicyUserLabels["tenant"]; tenant != "" {
		if env := p.Incident.PolicyUserLabels["env"]; env != "" {
			tenant += "/" + env
		}
		header = "[" + tenant + "] " + header
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s *%s*", stateEmoji(p.Incident.State), header)

	if content := p.Incident.Documentation.Content; content != "" {
		b.WriteString("\n")
		b.WriteString(toMrkdwn(content))
	}

	if p.Incident.URL != "" {
		fmt.Fprintf(&b, "\n<%s|View incident in GCP Console>", p.Incident.URL)
	}

	return b.String()
}
