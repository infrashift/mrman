---
x-okfw-id: "01a24025-a189-7d9f-beb9-112078a9d49b"
title: "ISSUE-002: The PR slug of an sshadowforge repository did not parse"
type: "issue"
x-okfw-kind: "issue"
tags:
  - "issue"
  - "forge"
  - "sshadowforge"
  - "closed"
x-okfw-created: "2026-12-04T02:22:17-06:00"
x-okfw-timestamp: "2026-12-04T02:22:17-06:00"
description: "slug.Parse asked for two repository segments, and an sshadowforge repository has one, so review findings and review advise did not find the session of mrman pr."
---

# ISSUE-002: The PR slug of an sshadowforge repository did not parse

# ISSUE-002: The PR slug of an sshadowforge repository did not parse

**Status:** closed (2026-12-04). **Source:** the live run of the review agent of sshadowforge (its PLAN v4, Phase 5).

## Description
A repository of sshadowforge has a name and no owner, so its PR slug has one repository segment: `sfd:forge.lab/widget/pr/7`. `slug.Parse` asked for two segments. So `mrman review findings --session <slug>` and `mrman review advise --session <slug>` did not find the session that `mrman pr --json` had made, and vizzini-bot failed on each review. The unit tests of Vizzini use a fake mrman, and the live test of the driver does not use a slug, so no test found it.

## Fix
`parsePr` takes one repository segment when the forge is sshadowforge. `TestParsePrSlugOfSshadowforge` checks the parse and the round trip, and a slug with no repository is still refused.

## Acceptance Criteria
- [x] The slug parses and round-trips; `make check` passes.
- [x] The review agent of sshadowforge runs vizzini-bot with mrman against a stack of the forge (its e2e, step 12).
