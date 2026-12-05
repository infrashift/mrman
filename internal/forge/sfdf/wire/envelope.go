package wire

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// The CloudEvent fields of the forge.
const (
	specVersion = "1.0"
	contentType = "application/json"
	// Source is the source of an event that a client writes. The forge has
	// one source for each client of a person.
	Source = "urn:infrashift:sshadowforge:tui:client"
	// ContentType is the media type of POST /v1/commands.
	ContentType = "application/cloudevents+json"
)

// ceTypes are the CloudEvent types of the kinds that mrman writes.
var ceTypes = map[int]string{
	KindComment:     "io.infrashift.sshadowforge.comment.created",
	KindDisposition: "io.infrashift.sshadowforge.disposition.changed",
	KindAdvisory:    "io.infrashift.sshadowforge.advisory.created",
	KindWaiver:      "io.infrashift.sshadowforge.finding.waived",
}

// Envelope is the CloudEvent that carries a signed event to the gateway.
// The gateway writes the auth context and the seal; a client sends neither.
type Envelope struct {
	SpecVersion     string `json:"specversion"`
	Type            string `json:"type"`
	Source          string `json:"source"`
	ID              string `json:"id"`
	Time            string `json:"time"`
	Subject         string `json:"subject,omitempty"`
	CorrelationID   string `json:"correlationid"`
	Kind            int    `json:"kind,omitempty"`
	DataContentType string `json:"datacontenttype"`
	Data            *Event `json:"data"`
}

// NewEnvelope puts a signed event in an envelope. An empty correlation ID
// makes a new one: use that for an action that starts a workflow.
func NewEnvelope(ev *Event, correlationID string) (*Envelope, error) {
	t, ok := ceTypes[ev.Kind]
	if !ok {
		return nil, fmt.Errorf("sfd: mrman does not write events of kind %d", ev.Kind)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("sfd: make an event ID: %w", err)
	}
	if correlationID == "" {
		c, err := uuid.NewV7()
		if err != nil {
			return nil, fmt.Errorf("sfd: make a correlation ID: %w", err)
		}
		correlationID = c.String()
	}
	env := &Envelope{
		SpecVersion: specVersion, Type: t, Source: Source, ID: id.String(),
		Time: time.Now().UTC().Format(time.RFC3339), CorrelationID: correlationID,
		Kind: ev.Kind, DataContentType: contentType, Data: ev,
	}
	if repo, ok := ev.Tag("repo"); ok {
		env.Subject = repo
	}
	return env, nil
}

// Marshal returns the JSON of the envelope.
func (e *Envelope) Marshal() ([]byte, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("sfd: encode the envelope: %w", err)
	}
	return raw, nil
}
