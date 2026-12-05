---
x-okfw-id: "01a23f6d-c444-7e5b-ab91-d2866867bf3e"
title: "ADR-0004: Advisor and Waiver are optional interfaces of a forge, on the CLI"
type: "ADR"
tags:
  - "adr"
  - "forge"
  - "cli"
x-okfw-created: "2026-12-03T23:01:28-06:00"
x-okfw-timestamp: "2026-12-03T23:01:28-06:00"
description: "Structured findings and waivers are two optional interfaces, as ThreadResolver is, and the JSON CLI exposes them because vizzini-bot runs the CLI."
---

# ADR-0004: Advisor and Waiver are optional interfaces of a forge, on the CLI

**Status:** Accepted
**Date:** 2026-12-03
**Source:** PLAN-sfd-driver.md, decision 6

## Context
sshadowforge has structured findings of an agent (kind 30010) and waivers of a maintainer (kind 30019). The other four forges have only comments. vizzini-bot does all forge work through the CLI of mrman; it does not import mrman.

## Decision
- `Advisor`: `PostAdvisory` writes one advisory of the four forms (finding, summary, withdrawal, resolution); `ListFindings` lists the findings, the summaries and the waivers of a head. `Waiver`: `Waive` waives a fingerprint or the review of a head, with a reason.
- One method for each kind of event keeps the interface the same as the CLI, which takes one JSON advisory.
- Callers find them with `AsAdvisor` and `AsWaiver`, through the wrappers, as with `AsThreadResolver`.
- The CLI gets `review findings`, `review advise` and `review waive`. On a forge with no such interface they fail with `unsupported`.
- `review resolve` on a thread whose root is an own finding writes the form `resolution`, with `--reply` as its body. It writes no comment: an agent has the relation `agent`, which writes advisories and not comments (the live test found this, 2026-12-04).
- The TUI shows the findings of the head in the view of a Vizzini report when no report file is given, and `:waive <reason>` waives the finding at the cursor.

## Consequences
- vizzini-bot (PLAN v4 Phase 4) picks findings when the forge has `Advisor`, and comments with markers when not.

## Alternatives considered
- **Findings as comments with markers on every forge.** The forge then cannot gate a merge on a finding, which is the point of PLAN v4.
