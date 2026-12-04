---
x-okfw-id: "01a23f6d-c3c3-79c9-9bb7-edaa09bb819e"
title: "ADR-0003: The sshadowforge driver reads the diff from a git mirror"
type: "ADR"
tags:
  - "adr"
  - "forge"
  - "sshadowforge"
x-okfw-created: "2026-12-03T23:01:27-06:00"
x-okfw-timestamp: "2026-12-03T23:01:27-06:00"
description: "The query API of the forge has no diff and no files, so the driver keeps a bare mirror for each repository and fetches it over sfd-gitd."
---

# ADR-0003: The sshadowforge driver reads the diff from a git mirror

**Status:** Accepted
**Date:** 2026-12-03
**Source:** PLAN-sfd-driver.md, decision 3

## Context
The gateway serves events and the read model. It does not serve diffs, files or commits. The read model names the branches of a pull request, not its commits.

## Decision
The driver keeps a bare mirror per repository under the cache directory of mrman. It fetches it over `sfd-gitd` with the git binary, `GIT_SSH_COMMAND` and the same ssh-agent. The diff, the lines, the commits, the head SHA and the base SHA come from the mirror. Each event of a review names the head that the person read, so the forge marks a finding on an older head as outdated.

## Consequences
- The first open of a large repository costs a clone.
- A push after the fetch is a race. The head tag of each event makes it visible, not silent.

## Alternatives considered
- **go-git.** mrman has it, but its SSH transport has no tested support for an agent certificate. The git binary is what users of `sfd-gitd` run.
- **A diff route in the gateway.** It would put git work in the gateway, which reads no git in compose.
