---
x-okfw-id: "01a23fef-8b86-73b5-8186-6830a293072c"
title: "ADR-0005: pr --json prints the capabilities, and review advise takes a list"
type: "ADR"
tags:
  - "adr"
  - "cli"
  - "sshadowforge"
x-okfw-created: "2026-12-04T01:23:13-06:00"
x-okfw-timestamp: "2026-12-04T01:23:13-06:00"
description: "pr --json prints the forge and its capabilities, with three new kinds of forge; review findings names the viewer; review advise takes a JSON array with one grant check."
---

# ADR-0005: pr --json prints the capabilities, and review advise takes a list

# ADR-0005: pr --json prints the capabilities, and review advise takes a list

**Status:** Accepted
**Date:** 2026-12-04
**Source:** Vizzini Milestone 4.9 (its ADR-0031 and ADR-0032), sshadowforge PLAN v4 Phase 4. Extends [ADR-0004](/decisions/adr-0004-advisor-and-waiver-are-optional-interfaces-of-a-forge-on-the-cli--01a23f6dc444.md).

## Context
vizzini-bot runs the CLI of mrman and does not import it. It had to tell the forges apart by the URL of the pull request: Azure DevOps for its status thread and for dispositions, and now SSHadowForge for structured findings. On SSHadowForge it writes each finding of a head again, so one `review advise` for each advisory would start mrman and garmr many times, and the grant bound `_maxComments` would count one each time. To find its own findings, the bot must also know which subject mrman acts as.

## Decision
- `forge.Capabilities` gets JSON names and three fields that say what kind of forge it is:
  - `StructuredFindings` (SSHadowForge),
  - `ThreadDispositions` and `SummaryThreads` (Azure DevOps).
- `pr --json` prints `forge` (the kind) and `capabilities`.
- `review findings` prints `viewer`: the login of the review metadata, which on SSHadowForge is the subject.
- `review advise --input` takes one object, as before, or a JSON array of 1 to 500 advisories. The grant is checked once, with `comments` counting the list. mrman writes the list in order and stops at the first that the forge refuses. It prints `{"posted":[…],"failed_at":N,"error":"…"}` and fails.
- The grant policy pack allows the event `advise`. It never allows `waive`.
- The TUI does not show a finding or a summary of an earlier head: its lines are those of that head.

## Consequences
- An agent picks its behaviour by capability. A new forge needs a field here, not a URL test in each agent.
- A list is not atomic. A caller puts its summary last, so that the summary records a head only when each finding before it is written.
- The GitHub test that each capability is true now names the three kinds of forge, and checks that they are false.
