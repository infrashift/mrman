---
x-okfw-id: "01a24660-3783-76e5-af9f-0041a1a5adfb"
title: "ADR-0006: The sshadowforge driver resolves an own thread of a person with the tag resolves"
type: "ADR"
tags:
  - "adr"
  - "sshadowforge"
  - "threads"
x-okfw-created: "2026-12-05T07:24:00-06:00"
x-okfw-timestamp: "2026-12-05T07:24:00-06:00"
description: "ResolveOwnThread on SSHadowForge resolves an own thread of a person with a comment that has the tag resolves, reads the state of the thread, and refuses a forge that gives no state."
---

# ADR-0006: The sshadowforge driver resolves an own thread of a person with the tag resolves

**Status:** Accepted
**Date:** 2026-12-05
**Source:** gap 3 of PLAN-sfd-driver.md; sshadowforge PLAN v12 and its ADR-0069. It follows [ISSUE-001](/issues/issue-001-a-driver-for-sshadowforge--01a23f6dbd8a.md) and [ADR-0004](/decisions/adr-0004-advisor-and-waiver-are-optional-interfaces-of-a-forge-on-the-cli--01a23f6dc444.md).

## Context
`ResolveOwnThread` closes a thread that the own identity started. On SSHadowForge it closed only the thread of an own finding of an agent, because the forge had no state for the thread of a person. The forge now has one: a comment (kind 30003) with the tag `resolves` or `reopens` names the first comment of the thread. The author of the thread and the author of the pull request can use them, and `GET /v1/items/{id}/threads` gives each thread a `state`.

## Decision
- **Resolve.** When the thread is not a finding, the driver finds it in the threads. It must start with a comment (kind 30003) of the viewer. The driver then writes a comment with the tag `resolves`, with the reply as its body. A resolved thread gives `already_resolved` and no event.
- **Only the own thread.** The forge also lets the author of the pull request resolve a thread of another person. The driver does not: the contract of `ResolveOwnThread` is the threads of the viewer, on each forge.
- **Refusals.** A thread of another subject gives `forbidden`, and an unknown thread `not_found`. A thread of a summary or a note gives `unsupported`.
- **An older forge.** A forge before ADR-0069 sends no `state`, and it keeps a `resolves` tag as a free tag, so the comment would change nothing. The driver refuses such a thread as `unsupported` before it writes.
- **The read.** `ListReviewThreads` sets `IsResolved` of a thread of a person from its `state`. `ThreadResolution` is true. A comment that only changed the state, with no reply, is not in the threads or the summaries.

## Consequences
- `mrman review resolve` works on the threads of a person on SSHadowForge, as on GitHub, GitLab and Azure DevOps.
- The live test gives the agent `forbidden` on the thread of the person. A resolution reads the threads and the viewer first, so the person needs a person certificate: the live test resolves the thread only in the lab of the forge, where the certificate is in an ssh-agent. On Docker and Podman the person signs with a plain key, which can only sign events.
- The driver does not reopen a thread: the `Forge` interface has no reopen.

## Alternatives
- **Write the resolution and then check the state.** Rejected: the wait for the read model can be zero, so a check after the write can race.
- **Resolve each thread that the forge allows.** Rejected: it breaks the contract of `ResolveOwnThread` that the other drivers keep.
