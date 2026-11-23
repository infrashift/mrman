---
x-okfw-id: "01a20977-ecf9-7571-b062-762a7c1f522c"
title: "Development workflow"
type: "Guide"
tags:
  - "conventions"
  - "workflow"
  - "meta"
x-okfw-created: "2026-11-23T11:33:04-06:00"
x-okfw-timestamp: "2026-11-23T11:33:04-06:00"
description: "The loop for each mrman change: branch, implement, make check until green, update the wiki and docs, pull request, merge on green CI, release by tag."
---

# Development workflow

# Development workflow

Every change follows this loop. Do not report or commit work while a gate fails.

1. **Find the work.** Search the wiki first: `okfw search "<topic>"`. Open work is in `okfw search --path issues --tag open`. If the change has no issue and is larger than a fix, file one.
2. **Branch.** Work on a branch from `main`: `feature/<name>`, `fix/<name>`, `ci/<name>` or `deps/<name>`. Do not commit to `main`.
3. **Tag the issue.** Run `okfw remove-tags <id> open && okfw add-tags <id> in-progress`.
4. **Implement.** Put logic in `internal/`. Keep `main.go` thin. A charmkit change ships as a `charmkit/vX.Y.Z` tag first (`docs/.../project/contributing.md`).
5. **Record decisions while you work.** Write an ADR when you make a design decision. File each bug or design debt that you find as an issue.
6. **Run the gates.** Run `make check`. Fix each failure and run it again. Do not weaken or delete tests.
7. **Update the docs.** Add or refresh the `docs/` pages for the change. Run `make docs-build`.
8. **Validate the wiki.** Run `okfw validate --all && okfw validate --okf`.
9. **Commit.** Commit code, wiki and docs together.
10. **Open a pull request.** Push the branch and run `gh pr create`. Wait for green CI on every check (`check` on ubuntu and macOS, `windows-build`, `release-shape`, `docs`).
11. **Merge.** Merge with a merge commit when CI is green.
12. **Close the issue.** Tick its acceptance criteria. Add a **Resolution** section with the pull request. Swap the tag `in-progress` → `closed`.
13. **Release when asked.** Tag a commit on `main` that has green CI: `git tag vX.Y.Z && git push origin vX.Y.Z`. Then verify the release: `sha256sum -c SHA256SUMS` and `gh attestation verify` on each archive, and `mrman --version`.
14. **Journal.** Add an entry to the `okfw daily` note of the day: what changed, what you learned, what is next.

See also: [Wiki conventions](/wiki-conventions--01a20977ca7f.md).
