---
x-okfw-id: "01a23f6d-bd8a-733c-80ce-a2d7f8064761"
title: "ISSUE-001: A driver for sshadowforge"
type: "Issue"
x-okfw-kind: "issue"
tags:
  - "issue"
  - "forge"
  - "sshadowforge"
  - "closed"
x-okfw-created: "2026-12-03T23:01:26-06:00"
x-okfw-timestamp: "2026-12-04T00:34:44-06:00"
description: "mrman gets a sixth forge, sshadowforge, so Vizzini can review its pull requests and a person can answer the findings."
---

# ISSUE-001: A driver for sshadowforge

**Status:** closed (2026-12-04).

## Description
Phase 3 of PLAN v4 of sshadowforge. The plan is [PLAN-sfd-driver.md](../../PLAN-sfd-driver.md). sshadowforge is an event-sourced forge on SSH: a write is a NOSTR event signed with SSHSIG, a read goes to the query API of the gateway, and the diff comes from git over sfd-gitd.

## Acceptance Criteria
- [x] Part 1: the wire format (event, SSHSIG, envelope, signed read, signers), pinned to a golden vector of the forge.
- [x] Part 2: the kind `sshadowforge`, `sfd://` targets and the host config.
- [x] Part 3: the read driver.
- [x] Part 4: the write driver, `Advisor` and `Waiver`.
- [x] Part 5: the findings in the TUI and in the JSON CLI.
- [x] Part 6: a live test against a stack of the forge.
- [x] Part 7: docs and wiki.
- [x] `make check` with the 85% coverage gate.

## Verification
- `make check`: green, total coverage 87.7%; `make docs-build`; `okfw validate --all` and `--okf`.
- The e2e of sshadowforge with `SFD_E2E_MRMAN` runs `TestLiveSshadowforge` against a stack of the forge on Docker and on Podman: green (2026-12-04).
- The lab of sshadowforge, part `mrman`: the person signs events and reads with an ACP person certificate in the ssh-agent; green (2026-12-04).

## What the live runs found
- An agent cannot write a comment, only advisories. `ResolveOwnThread` now puts the reply in the body of the resolution and writes no comment (ADR-0004).
- An ssh-agent gives a certificate as an `*agent.Key`. The driver did not see the certificate that `acpctl login` puts next to the key, and refused to choose. `wire.CertificateOf` parses it (ADR-0002).

## Notes
The forge needs a list of pull requests with numbers (gap 1 of the plan) before part 3.

## Related
- [ADR-0001](../decisions/) to ADR-0004.
