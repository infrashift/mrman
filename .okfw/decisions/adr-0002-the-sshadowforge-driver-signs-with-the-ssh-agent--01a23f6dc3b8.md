---
x-okfw-id: "01a23f6d-c3b8-7c17-aaaf-1fe7e11133a7"
title: "ADR-0002: The sshadowforge driver signs with the ssh-agent"
type: "ADR"
tags:
  - "adr"
  - "forge"
  - "sshadowforge"
  - "security"
x-okfw-created: "2026-12-03T23:01:27-06:00"
x-okfw-timestamp: "2026-12-03T23:01:27-06:00"
description: "A person signs events and reads with the person certificate of ACP in the ssh-agent; a machine uses a key file with an optional certificate and a token."
---

# ADR-0002: The sshadowforge driver signs with the ssh-agent

**Status:** Accepted
**Date:** 2026-12-03
**Source:** PLAN-sfd-driver.md, decision 2

## Context
ACP gives a person no token. A person proves identity with a key, or with a short person certificate that `acpctl login` puts in the ssh-agent. The gateway admits an event signed with it, and a read signed in the namespace `sshadowforge.read` (`Authorization: SFD-SSHSIG`).

## Decision
- With no `key_file`, the driver signs with the ssh-agent. A certificate of the named key wins over the plain key. With no name, it takes the one Ed25519 key, or the one certificate.
- With `key_file` (a machine, such as the review agent), it signs with the key, and with `<key_file>-cert.pub` when that file exists. A token from the host config goes in `Authorization: Bearer`; then reads use the token.
- The driver never reads a private key out of the agent.
- A signer of the agent gives its key as an `*agent.Key`, not as an `*ssh.Certificate`. The driver finds a certificate by its type and parses it (`wire.CertificateOf`). The lab of the forge found this with `acpctl login`, which puts the key and its certificate in the agent (2026-12-04).

## Consequences
- A person certificate lives minutes. When the agent has no key, the error tells the person to run `acpctl login`.

## Alternatives considered
- **A token for each person.** ACP does not give one (ADR-0028 of the forge).
