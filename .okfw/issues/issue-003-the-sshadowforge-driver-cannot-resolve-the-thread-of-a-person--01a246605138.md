---
x-okfw-id: "01a24660-5138-77a3-88d3-ee517f523264"
title: "ISSUE-003: The sshadowforge driver cannot resolve the thread of a person"
type: "issue"
x-okfw-kind: "issue"
tags:
  - "issue"
  - "sshadowforge"
  - "threads"
x-okfw-created: "2026-12-05T07:24:07-06:00"
x-okfw-timestamp: "2026-12-05T07:24:07-06:00"
description: "ResolveOwnThread on SSHadowForge refused the own thread of a person, because the forge had no state for it; the forge now has one."
---

# ISSUE-003: The sshadowforge driver cannot resolve the thread of a person

**Status:** closed (2026-12-05). **Source:** gap 3 of PLAN-sfd-driver.md; sshadowforge ISSUE-026, closed by its PLAN v12.

## Description
On SSHadowForge, `ResolveOwnThread` refused the thread of a person as `unsupported`, because the forge had no state for it. So `mrman review resolve` did not close the own thread of a person, and `ThreadResolution` was false. The forge now has the tags `resolves` and `reopens` of kind 30003 and a `state` for each thread.

## Fix
[ADR-0006](/decisions/adr-0006-the-sshadowforge-driver-resolves-an-own-thread-of-a-person-with-the-tag-resolves--01a246603783.md): the driver resolves an own thread of a person with a comment that has the tag `resolves`, and reads its state.

## Acceptance Criteria
- [x] `make check` passes, with tests for a resolution, a resolved thread, a thread of another subject, an unknown thread and a forge with no state.
- [x] In the e2e of sshadowforge, on Docker and Podman, the live test gets `forbidden` when the agent resolves the thread of the person. There the person signs with a plain key, which cannot read, so it does not resolve. Passed on 2026-12-05 on Docker and Podman.
- [x] The lab part `mrman` of sshadowforge passes, with the person certificate in an ssh-agent. Passed on 2026-12-05: the person resolved its thread, and a second call gave `already_resolved`.
