// Package wire is the wire format of sshadowforge: a NOSTR event (NIP-01)
// signed with an OpenSSH SSHSIG, in a CloudEvent envelope, and the header of
// a signed read of the query API.
//
// mrman does not import sshadowforge (its packages are internal, and the
// module pulls PostgreSQL, NATS and CUE). This package implements the same
// bytes. The gateway checks each event against its CUE contract, so a
// mismatch is refused, never accepted. The golden vector in the tests comes
// from the forge's own code.
package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// The kinds that mrman writes or reads.
const (
	KindPR          = 30002
	KindComment     = 30003
	KindDisposition = 30004
	KindAdvisory    = 30010
	KindWaiver      = 30019
)

// Event is a NIP-01 event. The names and the order of the fields agree with
// the wire contract of the forge.
type Event struct {
	ID        string     `json:"id"`
	PubKey    string     `json:"pubkey"`
	CreatedAt int64      `json:"created_at"`
	Kind      int        `json:"kind"`
	Tags      [][]string `json:"tags"`
	Content   string     `json:"content"`
	Sig       string     `json:"sig"`
}

// NewEvent returns an unsigned event of kind with the time now.
func NewEvent(kind int, tags [][]string, content string) *Event {
	if tags == nil {
		tags = [][]string{}
	}
	return &Event{CreatedAt: time.Now().Unix(), Kind: kind, Tags: tags, Content: content}
}

// Tag returns the value of the first tag with the given name.
func (e *Event) Tag(name string) (string, bool) {
	for _, t := range e.Tags {
		if len(t) >= 2 && t[0] == name {
			return t[1], true
		}
	}
	return "", false
}

// Canonical returns the bytes that NIP-01 hashes and that the signature
// covers: [0, pubkey, created_at, kind, tags, content] with no white space
// and no HTML escapes. Go escapes <, > and & by default; the forge does not,
// so an escape here gives another ID and a refused event.
func (e *Event) Canonical() ([]byte, error) {
	tags := e.Tags
	if tags == nil {
		tags = [][]string{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode([]any{0, e.PubKey, e.CreatedAt, e.Kind, tags, e.Content}); err != nil {
		return nil, fmt.Errorf("sfd: serialize the event: %w", err)
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// Sign sets PubKey, ID and Sig with signer. It replaces the values that the
// event has, so a caller cannot get a signature over an ID of its choice.
func (e *Event) Sign(signer ssh.Signer) error {
	pub, err := NormalizePubKey(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	if err != nil {
		return err
	}
	e.PubKey = pub
	ser, err := e.Canonical()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(ser)
	e.ID = hex.EncodeToString(sum[:])
	armor, err := signSSHSIG(signer, EventNamespace, ser)
	if err != nil {
		return err
	}
	e.Sig = armor
	return nil
}

// NormalizePubKey returns a key in the authorized_keys form with no
// comment. The key is in the canonical form, so two clients that disagree
// about a comment would compute two IDs for one event.
func NormalizePubKey(s string) (string, error) {
	pub, err := parseAuthorized([]byte(s))
	if err != nil {
		return "", fmt.Errorf("sfd: parse the public key: %w", err)
	}
	if !SignerKeyType(pub.Type()) {
		return "", fmt.Errorf("sfd: the key type is %s; the forge needs an Ed25519 key, a FIDO Ed25519 key or a certificate of one", pub.Type())
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))), nil
}

// parseAuthorized parses one key in the authorized_keys form, with its
// comment and options dropped.
func parseAuthorized(b []byte) (ssh.PublicKey, error) {
	pub, _, _, _, err := ssh.ParseAuthorizedKey(b) //nolint:dogsled // the comment, options and rest do not matter
	return pub, err
}

// SignerKeyType tells if a key type can sign for the forge: Ed25519, Ed25519
// on a FIDO token, or a certificate of one of the two.
func SignerKeyType(t string) bool {
	switch t {
	case ssh.KeyAlgoED25519, ssh.KeyAlgoSKED25519, ssh.CertAlgoED25519v01, ssh.CertAlgoSKED25519v01:
		return true
	}
	return false
}
