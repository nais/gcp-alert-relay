package relay

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testConfig() Config {
	return Config{
		Username:     "gcp-monitoring",
		Password:     "secret-token",
		SlackToken:   "xoxb-test",
		SlackChannel: "#alerts",
	}
}

func validPayload() string {
	return `{
		"version": "1.1",
		"incident": {
			"incident_id": "abc123",
			"policy_name": "[nav] Certificate expiry",
			"state": "open",
			"severity": "ERROR",
			"summary": "Certificate expires soon",
			"url": "https://console.cloud.google.com/monitoring/alerting/incidents/abc123",
			"resource_name": "projects/nais-dev-1337",
			"started_at": 1733750000,
			"policy_user_labels": {"scope": "urgent", "tenant": "nav", "env": "prod"},
			"documentation": {
				"content": "Certificate expires soon!\nMore details: [Alerting policy](https://console.cloud.google.com/monitoring/alerting?project=nais-dev-1337)",
				"mime_type": "text/markdown"
			}
		}
	}`
}

func TestUnauthorized(t *testing.T) {
	h := NewHandler(testConfig())

	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/", strings.NewReader(validPayload())),
		func() *http.Request {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(validPayload()))
			r.SetBasicAuth("gcp-monitoring", "wrong")
			return r
		}(),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d", rec.Code)
		}
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := NewHandler(testConfig())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("gcp-monitoring", "secret-token")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", rec.Code)
	}
}

func TestBadPayload(t *testing.T) {
	h := NewHandler(testConfig())
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("not json"))
	req.SetBasicAuth("gcp-monitoring", "secret-token")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestHappyPath(t *testing.T) {
	var received map[string]any
	slack := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer xoxb-test" {
			t.Errorf("missing bearer token, got %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &received); err != nil {
			t.Errorf("slack request not json: %v", err)
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer slack.Close()

	h := NewHandler(testConfig())
	h.slack.baseURL = slack.URL

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(validPayload()))
	req.SetBasicAuth("gcp-monitoring", "secret-token")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if received["channel"] != "#alerts" {
		t.Errorf("wrong channel: %v", received["channel"])
	}
	text, _ := received["text"].(string)
	if !strings.Contains(text, "*[nav/prod] Certificate expires soon*") {
		t.Errorf("missing header in slack text:\n%s", text)
	}
	if received["icon_emoji"] != ":nav:" {
		t.Errorf("wrong icon_emoji: %v", received["icon_emoji"])
	}
	if !strings.Contains(text, "<https://console.cloud.google.com/monitoring/alerting?project=nais-dev-1337|Alerting policy>") {
		t.Errorf("markdown link not converted to mrkdwn:\n%s", text)
	}
	if !strings.Contains(text, "<https://console.cloud.google.com/monitoring/alerting/incidents/abc123|View incident in GCP Console>") {
		t.Errorf("missing incident link:\n%s", text)
	}
}

func TestNoLabelsFallsBackToPlainHeader(t *testing.T) {
	var received map[string]any
	slack := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &received)
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer slack.Close()

	h := NewHandler(testConfig())
	h.slack.baseURL = slack.URL

	payload := `{"version":"1.1","incident":{"state":"open","summary":"Resolved","documentation":{}}}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(payload))
	req.SetBasicAuth("gcp-monitoring", "secret-token")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	text, _ := received["text"].(string)
	if !strings.Contains(text, "*Resolved*") {
		t.Errorf("unexpected header:\n%s", text)
	}
	if _, exists := received["icon_emoji"]; exists {
		t.Errorf("icon_emoji should be omitted without tenant label, got %v", received["icon_emoji"])
	}
}

func TestClosedIncidentRendersResolved(t *testing.T) {
	var received map[string]any
	slack := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &received)
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer slack.Close()

	h := NewHandler(testConfig())
	h.slack.baseURL = slack.URL

	payload := `{
		"version": "1.1",
		"incident": {
			"incident_id": "xyz789",
			"policy_name": "kafka-cost has not completed successfully for 25 hours",
			"state": "closed",
			"summary": "kafka-cost has not run successfully for 25 hours",
			"url": "https://console.cloud.google.com/monitoring/alerting/incidents/xyz789",
			"policy_user_labels": {"repo": "aiven-cost", "job": "kafka-cost"},
			"documentation": {
				"content": "The kafka-cost CronJob writes cost data to BigQuery daily.",
				"mime_type": "text/markdown",
				"subject": "kafka-cost has not run successfully for 25 hours"
			}
		}
	}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(payload))
	req.SetBasicAuth("gcp-monitoring", "secret-token")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	text, _ := received["text"].(string)
	if !strings.Contains(text, "*:white_check_mark: Resolved:* kafka-cost has not run successfully for 25 hours") {
		t.Errorf("missing resolved header:\n%s", text)
	}
	if strings.Contains(text, "writes cost data to BigQuery") {
		t.Errorf("documentation body should be dropped for closed incidents:\n%s", text)
	}
	if !strings.Contains(text, "<https://console.cloud.google.com/monitoring/alerting/incidents/xyz789|View incident in GCP Console>") {
		t.Errorf("missing incident link:\n%s", text)
	}
}

func TestSlackFailureBecomes502(t *testing.T) {
	slack := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "channel_not_found"})
	}))
	defer slack.Close()

	h := NewHandler(testConfig())
	h.slack.baseURL = slack.URL

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(validPayload()))
	req.SetBasicAuth("gcp-monitoring", "secret-token")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("expected 502 so GCP retries, got %d", rec.Code)
	}
}

func TestToMrkdwn(t *testing.T) {
	for name, tt := range map[string]struct {
		in, want string
	}{
		"link":            {"see [the docs](https://example.com)", "see <https://example.com|the docs>"},
		"multiple links":  {"[a](https://a.example) and [b](https://b.example)", "<https://a.example|a> and <https://b.example|b>"},
		"no link":         {"plain text", "plain text"},
		"slack subteam":   {"<!subteam^SB8KS4WAV|nais-vakt>", "<!subteam^SB8KS4WAV|nais-vakt>"},
		"not a http link": {"[x](not-a-url)", "[x](not-a-url)"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := toMrkdwn(tt.in); got != tt.want {
				t.Errorf("toMrkdwn(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
