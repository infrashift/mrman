package sfdf

import (
	"encoding/json"
	"time"
)

// The JSON of the query API of sshadowforge (cmd/sfd-gateway and
// internal/readmodel of the forge).

// apiPull is a row of GET /v1/repos/{repo}/pulls and /pulls/{number}.
type apiPull struct {
	ID        string    `json:"id"`
	RepoID    string    `json:"repo_id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	BaseRef   string    `json:"base_ref"`
	HeadRef   string    `json:"head_ref"`
	CreatedAt time.Time `json:"created_at"`
	Number    uint64    `json:"number"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
}

// apiAnchor is the anchor of a comment or a finding.
type apiAnchor struct {
	Path  string `json:"path"`
	Start uint32 `json:"start"`
	End   uint32 `json:"end"`
	Side  string `json:"side"`
}

// apiComment is one comment of a thread: a person (kind 30003) or an
// advisory (kind 30010).
type apiComment struct {
	ID        string     `json:"id"`
	Kind      int        `json:"kind"`
	Subject   string     `json:"subject"`
	ReplyTo   string     `json:"reply_to"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	Anchor    *apiAnchor `json:"anchor"`
	// Action is "resolve" or "reopen" on a comment that changed the state
	// of its thread (ADR-0069 of the forge).
	Action string `json:"action"`
}

// apiThread is GET /v1/items/{id}/threads: the first comment and its
// answers.
type apiThread struct {
	ID string `json:"id"`
	// State is "open" or "resolved" for a thread of a person, and the
	// stored state of the finding for a thread of an advisory. A forge
	// before ADR-0069 sends no state.
	State    string       `json:"state"`
	Anchor   *apiAnchor   `json:"anchor"`
	Comments []apiComment `json:"comments"`
}

// payload is the ForgePayload of a pull request of the forge: the IDs that
// each later call needs, so it does not resolve them again.
type payload struct {
	ID      string `json:"id"`
	RepoID  string `json:"repo_id"`
	BaseRef string `json:"base_ref"`
	HeadRef string `json:"head_ref"`
}

func (p payload) raw() json.RawMessage {
	b, _ := json.Marshal(p) //nolint:errchkjson // four strings always encode
	return b
}
