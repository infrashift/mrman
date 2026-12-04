package wire

import (
	"testing"
	"time"
)

// The golden vector comes from the code of sshadowforge (internal/nostr,
// 2026-12-03): the Ed25519 key of the seed 0x2a repeated, and one event.
// Ed25519 signatures are deterministic, so mrman must give the same bytes.
const (
	goldenPubKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBl/ayPhbIUyxqvIOPrNXqeJvgx2spIDNAOb+os9No1h"
	goldenID     = "f9d4fd368ed495646c426b8a2552daca7a538479bbe35396ef71fd49a600d595"
	goldenSig    = `-----BEGIN SSH SIGNATURE-----
U1NIU0lHAAAAAQAAADMAAAALc3NoLWVkMjU1MTkAAAAgGX9rI+FshTLGq8g4+s1e
p4m+DHaykgM0A5v6iz02jWEAAAASc3NoYWRvd2ZvcmdlLmV2ZW50AAAAAAAAAAZz
aGEyNTYAAABTAAAAC3NzaC1lZDI1NTE5AAAAQAZzR5UeaZYDa1r23PYxD9C+B0I7
KULw4ytUpaqy31U8JjZ89LEzYOAWwkF/QpaIqTmd34qtM/uuD0qoiXQ90Qg=
-----END SSH SIGNATURE-----
`
	goldenRead = "SFD-SSHSIG eyJrZXkiOiJzc2gtZWQyNTUxOSBBQUFBQzNOemFDMWxaREkxTlRFNUFBQUFJQmwvYXlQaGJJVXl4cXZJT1ByTlhxZUp2Z3gyc3BJRE5BT2Irb3M5Tm8xaCIsInNpZyI6Ii0tLS0tQkVHSU4gU1NIIFNJR05BVFVSRS0tLS0tXG5VMU5JVTBsSEFBQUFBUUFBQURNQUFBQUxjM05vTFdWa01qVTFNVGtBQUFBZ0dYOXJJK0ZzaFRMR3E4ZzQrczFlXG5wNG0rREhheWtnTTBBNXY2aXowMmpXRUFBQUFSYzNOb1lXUnZkMlp2Y21kbExuSmxZV1FBQUFBQUFBQUFCbk5vXG5ZVEkxTmdBQUFGTUFBQUFMYzNOb0xXVmtNalUxTVRrQUFBQkFtVUlWUVppNVF2Z1VNcElRN2l0bTB0SHNJWEpiXG41R2NlRzFEYVZaSWtmWmNvNFl0Q0JhcHdHUkRpRDBDcGozUVp4MnVqdldGS2M5Vkw3K25mRXhneUJRPT1cbi0tLS0tRU5EIFNTSCBTSUdOQVRVUkUtLS0tLVxuIiwidGltZSI6MTcwMDAwMDAwMH0="
)

func TestTheGoldenVectorOfTheForge(t *testing.T) {
	s := testSigner(t, 0x2a)
	ev := &Event{CreatedAt: 1700000000, Kind: KindComment, Tags: [][]string{{"repo", "r"}, {"parent", "p"}},
		Content: "a <b> & \"c\" é\n"}
	if err := ev.Sign(s); err != nil {
		t.Fatal(err)
	}
	if ev.PubKey != goldenPubKey || ev.ID != goldenID || ev.Sig != goldenSig {
		t.Errorf("the event is not the event of the forge:\npubkey %s\nid %s\nsig\n%s", ev.PubKey, ev.ID, ev.Sig)
	}
	rd, err := ReadAuthorization(s, "GET", "/v1/whoami", time.Unix(1700000000, 0))
	if err != nil || rd != goldenRead {
		t.Errorf("the signed read is not the read of the forge: %s %v", rd, err)
	}
}
