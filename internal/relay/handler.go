package relay

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
)

type Config struct {
	Username     string
	Password     string
	SlackToken   string
	SlackChannel string
}

type Handler struct {
	config Config
	slack  *SlackClient
}

func NewHandler(cfg Config) *Handler {
	return &Handler{
		config: cfg,
		slack:  NewSlackClient(cfg.SlackToken),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !h.authorized(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="alert-relay"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var p Payload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&p); err != nil {
		slog.Warn("undecodable payload", "error", err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	slog.Info("received incident",
		"incident_id", p.Incident.IncidentID,
		"policy", p.Incident.PolicyName,
		"state", p.Incident.State,
		"resource", p.Incident.ResourceName,
	)

	if err := h.slack.PostMessage(r.Context(), h.config.SlackChannel, formatMessage(p), tenantEmoji(p)); err != nil {
		slog.Error("slack delivery failed", "incident_id", p.Incident.IncidentID, "error", err)
		// 5xx so GCP Monitoring retries the delivery instead of dropping it.
		http.Error(w, "slack delivery failed", http.StatusBadGateway)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) authorized(r *http.Request) bool {
	username, password, ok := r.BasicAuth()
	if !ok {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(username), []byte(h.config.Username)) == 1 &&
		subtle.ConstantTimeCompare([]byte(password), []byte(h.config.Password)) == 1
}
