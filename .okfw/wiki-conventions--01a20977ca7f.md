---
x-okfw-id: "01a20977-ca7f-762c-9172-b792d4a188e9"
title: "Wiki conventions"
type: "Guide"
tags:
  - "conventions"
  - "meta"
x-okfw-created: "2026-11-23T11:32:55-06:00"
x-okfw-timestamp: "2026-11-23T11:32:55-06:00"
description: "Layout and authoring conventions for architecture notes, specs, ADRs, issues and daily notes in mrman's wiki."
---

# Wiki conventions

# Wiki conventions

This guide tells you how to organize mrman's project knowledge in its OKF wiki (`.okfw/`). Create concepts with `okfw create` or the okfw MCP `okfw_create` tool. Do not write frontmatter by hand. Search before you write, link actively, and keep one idea per concept with a one-sentence `description`.

## Layout
| Path | Type | Contents |
|---|---|---|
| `architecture/` | `Architecture` | System overview, package boundaries, forge drivers, data flow. |
| `specs/` | `Spec` | Technical specifications, such as the agent JSON CLI contract and the config schema. A spec gives the intent; the code is the implementation. |
| `decisions/` | `ADR` | Architecture decision records. |
| `issues/` | `Issue` (kind `issue`) | Tracked work: features, bugs and design debt. |
| `daily/` | daily note | `okfw daily`. A journal of what changed, what you learned and what is next. |

## ADRs (`decisions/`)
- The title is `ADR-NNNN: <decision>`, numbered in sequence. Never use a number again.
- `okfw create "ADR-NNNN: <title>" --path decisions --type ADR --tags adr,<topic> -d "<one sentence>" --body "<markdown>"`
- Body: **Status** (Proposed / Accepted / Superseded by ADR-XXXX), **Date**, **Source**, then **Context**, **Decision**, **Consequences**, **Alternatives considered**.
- To supersede an ADR, write the new ADR with a link to the old one. Update the Status line of the old one. Run `okfw set-lifecycle <id> deprecated --superseded-by <new>`.

## Issues (`issues/`)
- The title is `ISSUE-NNN: <summary>`, numbered in sequence.
- `okfw create "ISSUE-NNN: <title>" --kind issue --path issues --type Issue --tags issue,open,<area> -d "<summary>" --body "<markdown>"`
- Body: a **Status** line, **Description**, **Acceptance Criteria** (checkboxes), **Notes**, **Related**. Link the pull request that delivers the issue.
- okfw has no issue-status field. Tags carry the state: `open` → `in-progress` → `closed`. Swap them with `okfw remove-tags` and `okfw add-tags`. Keep the Status line in sync. When you close an issue, add a **Resolution** section with the pull request and the release.
- To find open work: `okfw search --path issues --tag open`.

## Housekeeping
- Use `okfw move` and `okfw delete`, not `mv` and `rm`. The okfw commands repair links and keep the `index.md` listings current.
- `status` is the OKF lifecycle field (`draft` / `stable` / `deprecated`), not task state. Mark superseded knowledge `deprecated`. Do not delete it.
- Do not edit `index.md` or `log.md`. okfw generates them.
- Custom metadata goes in keys named `x-<producer>-<name>`. Keys named `x-okfw-*` belong to okfw.
- Before you commit wiki changes, run `okfw validate --all && okfw validate --okf`.

See also: [Development workflow](/development-workflow--01a20977ecf9.md).
