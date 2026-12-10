# GCP Alert Relay

Receives GCP Monitoring alert webhooks and reposts them to Slack.

Deployed as a public Cloud Run service in the `nais-io` project.
The workflow pushes image tags of the form `YYYY-MM-DD-HHmmss-sha`.
Deploying a new version means bumping `alert_relay_image_tag` in `terraform.tfvars` in nais-io-terraform-modules and applying with Atlantis.
The `update-versions` workflow there does the bump automatically as a daily PR.

## Flow

```
GCP alert policy -> webhook_basicauth channel -> alert-relay -> Slack chat.postMessage
```

Returns 502 if Slack delivery fails so that GCP Monitoring retries instead of dropping the alert.

## Local development

```sh
mise run test

WEBHOOK_USERNAME=gcp-monitoring WEBHOOK_PASSWORD=hunter2 \
SLACK_BOT_TOKEN=xoxb-... SLACK_CHANNEL=#some-test-channel \
go run ./cmd/alert-relay

curl -u gcp-monitoring:hunter2 localhost:8080 -d '{
  "version": "1.1",
  "incident": {
    "incident_id": "test",
    "policy_name": "test policy",
    "state": "open",
    "summary": "Something is on fire",
    "url": "https://example.com",
    "documentation": {"content": "Details: [link](https://example.com)", "mime_type": "text/markdown"}
  }
}'
```
