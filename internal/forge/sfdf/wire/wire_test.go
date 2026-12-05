package wire

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func testSigner(t *testing.T, seed byte) ssh.Signer {
	t.Helper()
	s, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// testCert returns a certificate signer of key, signed by a throwaway CA.
func testCert(t *testing.T, key ssh.Signer) ssh.Signer {
	t.Helper()
	ca := testSigner(t, 0xca)
	cert := &ssh.Certificate{Key: key.PublicKey(), CertType: ssh.UserCert, KeyId: "forge/user:p",
		ValidPrincipals: []string{"p"}, ValidBefore: ssh.CertTimeInfinity}
	if err := cert.SignCert(rand.Reader, ca); err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewCertSigner(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// verify checks an armored SSHSIG in namespace ns over message with the key
// in the blob, as the gateway does.
func verify(t *testing.T, armor, ns string, message []byte) ssh.PublicKey {
	t.Helper()
	block, _ := pem.Decode([]byte(armor))
	if block == nil || block.Type != sshsigPEMType {
		t.Fatalf("not an SSHSIG armor: %q", armor)
	}
	var blob struct {
		Magic     [6]byte
		Version   uint32
		PublicKey string
		Namespace string
		Reserved  string
		HashAlg   string
		Signature string
	}
	if err := ssh.Unmarshal(block.Bytes, &blob); err != nil {
		t.Fatal(err)
	}
	if string(blob.Magic[:]) != sshsigMagic || blob.Namespace != ns || blob.HashAlg != sshsigHashAlg {
		t.Fatalf("the blob: %+v", blob)
	}
	pub, err := ssh.ParsePublicKey([]byte(blob.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	var sig ssh.Signature
	if err = ssh.Unmarshal([]byte(blob.Signature), &sig); err != nil {
		t.Fatal(err)
	}
	h := sha256Sum(message)
	signed := ssh.Marshal(struct {
		Magic                              [6]byte
		Namespace, Reserved, HashAlg, Hash string
	}{magic(), ns, "", sshsigHashAlg, string(h)})
	if err = pub.Verify(signed, &sig); err != nil {
		t.Fatalf("the signature does not verify: %v", err)
	}
	return pub
}

func TestTheCanonicalFormHasNoEscapes(t *testing.T) {
	ev := &Event{PubKey: "ssh-ed25519 AAAA", CreatedAt: 1700000000, Kind: KindComment,
		Tags: [][]string{{"repo", "r"}}, Content: "a <b> & \"c\" é\n"}
	got, err := ev.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	want := `[0,"ssh-ed25519 AAAA",1700000000,30003,[["repo","r"]],"a <b> & \"c\" é\n"]`
	if string(got) != want {
		t.Fatalf("canonical:\n got %s\nwant %s", got, want)
	}
	ev.Tags = nil
	if got, _ = ev.Canonical(); !strings.Contains(string(got), ",[],") {
		t.Errorf("nil tags are not []: %s", got)
	}
}

func TestSignAnEventWithAKeyAndACertificate(t *testing.T) {
	key := testSigner(t, 1)
	for name, s := range map[string]ssh.Signer{"key": key, "certificate": testCert(t, key)} {
		ev := NewEvent(KindComment, [][]string{{"repo", "r"}}, "hello")
		ev.ID, ev.Sig = "chosen", "chosen"
		if err := ev.Sign(s); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ser, _ := ev.Canonical()
		if ev.ID != hexSum(ser) || !strings.HasPrefix(ev.PubKey, s.PublicKey().Type()+" ") {
			t.Errorf("%s: id %s pubkey %s", name, ev.ID, ev.PubKey)
		}
		pub := verify(t, ev.Sig, EventNamespace, ser)
		if !bytes.Equal(pub.Marshal(), s.PublicKey().Marshal()) {
			t.Errorf("%s: the blob does not hold the key of the signer", name)
		}
	}
}

func TestOpenSSHVerifiesTheSignature(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen")
	}
	s := testSigner(t, 2)
	ev := NewEvent(KindAdvisory, [][]string{{"repo", "r"}}, "<&>")
	if err = ev.Sign(s); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	signers := filepath.Join(dir, "allowed")
	sigFile := filepath.Join(dir, "sig")
	if err = os.WriteFile(signers, []byte("p "+ev.PubKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(sigFile, []byte(ev.Sig), 0o600); err != nil {
		t.Fatal(err)
	}
	ser, _ := ev.Canonical()
	cmd := exec.Command(keygen, "-Y", "verify", "-f", signers, "-I", "p", "-n", EventNamespace, "-s", sigFile)
	cmd.Stdin = bytes.NewReader(ser)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen -Y verify: %v: %s", err, out)
	}
}

func TestReadAuthorization(t *testing.T) {
	s := testCert(t, testSigner(t, 3))
	at := time.Unix(1700000000, 0)
	h, err := ReadAuthorization(s, "GET", "/v1/whoami?x=1", at)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(h, ReadScheme+" "))
	if err != nil || !strings.HasPrefix(h, ReadScheme+" ") {
		t.Fatalf("header %q: %v", h, err)
	}
	var proof struct {
		Key  string `json:"key"`
		Time int64  `json:"time"`
		Sig  string `json:"sig"`
	}
	if err = json.Unmarshal(raw, &proof); err != nil {
		t.Fatal(err)
	}
	if proof.Time != at.Unix() || !strings.HasPrefix(proof.Key, ssh.CertAlgoED25519v01+" ") {
		t.Errorf("proof %+v", proof)
	}
	msg := ReadMessage("GET", "/v1/whoami?x=1", at.Unix())
	if string(msg) != "sfd-read-v1\nGET\n/v1/whoami?x=1\n1700000000" {
		t.Errorf("message %q", msg)
	}
	verify(t, proof.Sig, ReadNamespace, msg)
}

func TestARefusedKeyType(t *testing.T) {
	ecdsa := "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEVGMvVbMvbKsk0Ty8L3Rc3TnfrD4kKsC5uF8NYsBi5x+MAo9z5k7J8l3cLlTyqvq+zGtFSk3hU0bKDBz7GmfB8="
	if _, err := NormalizePubKey(ecdsa); err == nil {
		t.Error("an ECDSA key normalized")
	}
	if _, err := NormalizePubKey("not a key"); err == nil {
		t.Error("garbage normalized")
	}
	k := authorized(testSigner(t, 10).PublicKey())
	if got, err := NormalizePubKey(k + " a comment\n"); err != nil || got != k {
		t.Errorf("the comment stays: %q %v", got, err)
	}
}

func TestTheEnvelope(t *testing.T) {
	ev := NewEvent(KindWaiver, [][]string{{"repo", "R"}}, "x")
	if err := ev.Sign(testSigner(t, 4)); err != nil {
		t.Fatal(err)
	}
	env, err := NewEnvelope(ev, "")
	if err != nil {
		t.Fatal(err)
	}
	if env.Type != "io.infrashift.sshadowforge.finding.waived" || env.Subject != "R" || len(env.ID) != 36 ||
		len(env.CorrelationID) != 36 || env.Kind != KindWaiver {
		t.Errorf("envelope %+v", env)
	}
	raw, err := env.Marshal()
	if err != nil || !bytes.Contains(raw, []byte(`"specversion":"1.0"`)) || bytes.Contains(raw, []byte("authcontext")) {
		t.Errorf("json %s: %v", raw, err)
	}
	if env, _ = NewEnvelope(ev, "c"); env.CorrelationID != "c" {
		t.Errorf("the correlation ID of the caller: %s", env.CorrelationID)
	}
	if _, err = NewEnvelope(NewEvent(KindPR, nil, ""), ""); err == nil {
		t.Error("an envelope of a kind that mrman does not write")
	}
}

func TestPickSigner(t *testing.T) {
	a, b := testSigner(t, 5), testSigner(t, 6)
	ca := testCert(t, a)
	rsaLike := otherKey{}
	if s, err := PickSigner([]ssh.Signer{rsaLike, a}, ""); err != nil || s != a {
		t.Errorf("the one Ed25519 key: %v", err)
	}
	if s, err := PickSigner([]ssh.Signer{a, ca}, ""); err != nil || s != ca {
		t.Errorf("a key and its certificate: %v", err)
	}
	if _, err := PickSigner([]ssh.Signer{a, b}, ""); err == nil {
		t.Error("two keys and no name")
	}
	if _, err := PickSigner(nil, ""); !errors.Is(err, ErrNoSigner) {
		t.Errorf("no key: %v", err)
	}
	if s, err := PickSigner([]ssh.Signer{a, ca, b}, authorized(a.PublicKey())); err != nil || s != ca {
		t.Errorf("the certificate of the named key wins: %v", err)
	}
	if s, err := PickSigner([]ssh.Signer{a, b}, authorized(b.PublicKey())+" comment"); err != nil || s != b {
		t.Errorf("the named key: %v", err)
	}
	if _, err := PickSigner([]ssh.Signer{a}, authorized(b.PublicKey())); !errors.Is(err, ErrNoSigner) {
		t.Errorf("a named key that the agent does not hold: %v", err)
	}
	if _, err := PickSigner([]ssh.Signer{a}, "junk"); err == nil {
		t.Error("a name that is not a key")
	}
}

func TestAgentSigner(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("no unix socket: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	keyring := agent.NewKeyring()
	if err = keyring.Add(agent.AddedKey{PrivateKey: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32))}); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _ = agent.ServeAgent(keyring, c) }()
		}
	}()
	t.Setenv("SSH_AUTH_SOCK", sock)
	s, err := AgentSigner("")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := CertificateOf(s.PublicKey()); ok {
		t.Error("a plain key is not a certificate")
	}
	ev := NewEvent(KindComment, nil, "x")
	if err = ev.Sign(s); err != nil {
		t.Fatal(err)
	}
	ser, _ := ev.Canonical()
	verify(t, ev.Sig, EventNamespace, ser)
	t.Setenv("SSH_AUTH_SOCK", "")
	if _, err = AgentSigner(""); !errors.Is(err, ErrNoSigner) {
		t.Errorf("no agent: %v", err)
	}
	t.Setenv("SSH_AUTH_SOCK", filepath.Join(t.TempDir(), "none"))
	if _, err = AgentSigner(""); err == nil {
		t.Error("a socket that does not exist")
	}
}

func TestKeyFileSigner(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "id")
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{8}, 32))
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := KeyFileSigner(path)
	if err != nil || s.PublicKey().Type() != ssh.KeyAlgoED25519 {
		t.Fatalf("the key: %v", err)
	}
	cs := testCert(t, s)
	if err = os.WriteFile(path+"-cert.pub", ssh.MarshalAuthorizedKey(cs.PublicKey()), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err = KeyFileSigner(path); err != nil || s.PublicKey().Type() != ssh.CertAlgoED25519v01 {
		t.Fatalf("the certificate: %v", err)
	}
	if err = os.WriteFile(path+"-cert.pub", ssh.MarshalAuthorizedKey(s.PublicKey().(*ssh.Certificate).Key), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = KeyFileSigner(path); err == nil {
		t.Error("a -cert.pub that is a plain key")
	}
	if err = os.WriteFile(path+"-cert.pub", []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = KeyFileSigner(path); err == nil {
		t.Error("a -cert.pub that does not parse")
	}
	if _, err = KeyFileSigner(filepath.Join(dir, "none")); err == nil {
		t.Error("no key file")
	}
	if err = os.WriteFile(path, []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = KeyFileSigner(path); err == nil {
		t.Error("a key file that does not parse")
	}
}

// otherKey is a signer of a key type that the forge refuses.
type otherKey struct{}

func (otherKey) PublicKey() ssh.PublicKey { return otherPub{} }
func (otherKey) Sign(_ io.Reader, _ []byte) (*ssh.Signature, error) {
	return nil, errors.New("no")
}

type otherPub struct{}

func (otherPub) Type() string                            { return ssh.KeyAlgoRSA }
func (otherPub) Marshal() []byte                         { return []byte("rsa") }
func (otherPub) Verify(_ []byte, _ *ssh.Signature) error { return errors.New("no") }

func TestARefusedSigner(t *testing.T) {
	if _, err := signSSHSIG(otherKey{}, EventNamespace, []byte("x")); err == nil {
		t.Error("an RSA signer signed")
	}
	ev := NewEvent(KindComment, nil, "")
	if err := ev.Sign(failingSigner{testSigner(t, 9)}); err == nil {
		t.Error("a failing signer")
	}
}

type failingSigner struct{ ssh.Signer }

func (failingSigner) Sign(_ io.Reader, _ []byte) (*ssh.Signature, error) {
	return nil, errors.New("the agent refused")
}

func sha256Sum(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

func hexSum(b []byte) string { return hex.EncodeToString(sha256Sum(b)) }

// acpctl login puts the key and its certificate in the agent: two entries.
// The agent gives the certificate as an *agent.Key; the signer is the
// certificate all the same.
func TestAgentSignerPicksTheCertificateOfALogin(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("no unix socket: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, 32))
	key, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := CertificateOf(testCert(t, key).PublicKey())
	keyring := agent.NewKeyring()
	for _, added := range []agent.AddedKey{{PrivateKey: priv}, {PrivateKey: priv, Certificate: cert}} {
		if err = keyring.Add(added); err != nil {
			t.Fatal(err)
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _ = agent.ServeAgent(keyring, c) }()
		}
	}()
	t.Setenv("SSH_AUTH_SOCK", sock)
	for _, want := range []string{"", authorized(key.PublicKey())} {
		s, err := AgentSigner(want)
		if err != nil {
			t.Fatalf("%q: %v", want, err)
		}
		got, ok := CertificateOf(s.PublicKey())
		if !ok || got.KeyId != cert.KeyId {
			t.Fatalf("%q: the signer is not the certificate: %s", want, s.PublicKey().Type())
		}
		auth, err := ReadAuthorization(s, "GET", "/v1/whoami", time.Unix(1, 0))
		if err != nil || !strings.HasPrefix(auth, "SFD-SSHSIG ") {
			t.Errorf("%q: a signed read: %q %v", want, auth, err)
		}
	}
	if _, ok := CertificateOf(fakeCertType{key.PublicKey()}); ok {
		t.Error("a key that claims the type of a certificate")
	}
}

// fakeCertType claims the type of a certificate over the blob of a key.
type fakeCertType struct{ ssh.PublicKey }

func (fakeCertType) Type() string { return "ssh-ed25519-cert-v01@openssh.com" }
