---
x-okfw-id: "01a23f6d-bd90-78bd-9069-6e1816f7cd52"
title: "ADR-0001: mrman implements the wire format of sshadowforge and does not import it"
type: "ADR"
tags:
  - "adr"
  - "forge"
  - "sshadowforge"
x-okfw-created: "2026-12-03T23:01:26-06:00"
x-okfw-timestamp: "2026-12-03T23:01:26-06:00"
description: "The driver writes the NOSTR event, the SSHSIG and the CloudEvent itself, pinned to a golden vector of the forge, because the forge has no public Go package."
---

# ADR-0001: mrman implements the wire format of sshadowforge and does not import it

**Status:** Accepted
**Date:** 2026-12-03
**Source:** PLAN-sfd-driver.md, decision 1

## Context
All of sshadowforge is in `internal/`, and its module pulls PostgreSQL, NATS and CUE. The wire format is small: the canonical JSON of NIP-01 with no HTML escapes, a SHA-256 ID, an OpenSSH SSHSIG (namespace `sshadowforge.event` for events, `sshadowforge.read` for reads), and a CloudEvent envelope.

## Decision
`internal/forge/sfdf/wire` implements the format. Its tests pin it to a golden vector that the code of the forge made (Ed25519 signatures are deterministic), and check each signature with `ssh-keygen -Y verify`. The live test proves that the gateway admits each kind that the driver writes.

## Consequences
- No dependency on an untagged module, and none of its server dependencies.
- A change of the wire format in the forge needs a change here. The gateway refuses a wrong event: a mismatch fails loudly, never silently.

## Alternatives considered
- **A public `pkg/` client in sshadowforge.** It would need a tag and a stable API before the format settles, and it pulls the module graph of the forge.
- **Shell out to `sfd-submit`.** One more binary for each user, and no typed errors.
