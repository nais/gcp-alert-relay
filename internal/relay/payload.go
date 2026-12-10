package relay

// Payload is the JSON body GCP Monitoring POSTs to webhook notification
// channels. Only the fields we use are modeled; the real payload has more.
// https://cloud.google.com/monitoring/support/notification-options
type Payload struct {
	Version  string   `json:"version"`
	Incident Incident `json:"incident"`
}

type Incident struct {
	IncidentID       string            `json:"incident_id"`
	PolicyName       string            `json:"policy_name"`
	ConditionName    string            `json:"condition_name"`
	State            string            `json:"state"` // open, acknowledged, closed
	Severity         string            `json:"severity"`
	Summary          string            `json:"summary"`
	URL              string            `json:"url"`
	ResourceName     string            `json:"resource_name"`
	StartedAt        int64             `json:"started_at"`
	EndedAt          int64             `json:"ended_at"`
	PolicyUserLabels map[string]string `json:"policy_user_labels"`
	Documentation    Documentation     `json:"documentation"`
}

type Documentation struct {
	Content  string `json:"content"`
	MimeType string `json:"mime_type"`
	Subject  string `json:"subject"`
}
