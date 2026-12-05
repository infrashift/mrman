# PLAN: the sshadowforge driver (`sfd`)

This is Phase 3 of PLAN v4 of sshadowforge (`../sshadowforge/PLAN.md`).
mrman gets a sixth forge: sshadowforge, an event-sourced forge on SSH. Then
Vizzini (`vizzini-bot`) can review a pull request of the forge through
mrman, and a person can read the findings of the agent and answer them in
the TUI.

Branch: `feature/sfd-driver` (from `chore/okfw-wiki`, which adds the wiki).
Gate: `make check` (with the 85% coverage gate), and a live test of the
driver against a stack of the forge.

## How sshadowforge differs from the other forges

| | GitHub, GitLab, Azure DevOps, Forgejo | sshadowforge |
|---|---|---|
| A write | REST or GraphQL with a token | A NOSTR event (NIP-01), signed with SSHSIG by an SSH key, in a CloudEvent, posted to `/v1/commands` of the gateway |
| Identity | The token | The key that signs. A person signs with a person certificate of ACP in the ssh-agent; ACP gives a person no token |
| A read | REST with a token | The query API of the gateway, with a signed read (`Authorization: SFD-SSHSIG …`) |
| The diff and the files | The API | No API. A local checkout that the driver fetches over `sfd-gitd` (SSH) |
| A write is | Synchronous | Asynchronous: the gateway admits it (202) and the projector writes it to the read model later |
| A review | One object | A set of events: comments (30003), a disposition (30004), advisories (30010), waivers (30019) |

## Decisions (recorded as ADRs in `.okfw/decisions/`)

1. **mrman implements the wire format itself and does not import
   sshadowforge.** All of sshadowforge is in `internal/`, and the module
   pulls PostgreSQL, NATS and CUE. The wire format is small: the canonical
   JSON of NIP-01, a SHA-256 ID, an OpenSSH SSHSIG (namespace
   `sshadowforge.event` for events and `sshadowforge.read` for reads), and a
   CloudEvent envelope. The gateway validates each event against its CUE
   contract, so it remains the boundary. Conformance comes from two checks:
   `ssh-keygen -Y verify` on each signature in the unit tests, and the
   live test, where the real gateway admits each kind that the driver
   writes.
2. **The signer is the ssh-agent.** The driver signs events and reads with
   the person certificate in the agent (`acpctl login`), or with a key file
   (`[[forge.hosts]] key_file`) for a machine, such as the review agent of
   Phase 5. It never reads a private key from the agent. It sends a bearer
   token only when the host config gives one (a machine).
3. **The diff comes from git, not from the API.** The driver keeps a bare
   mirror per repository under the cache directory of mrman, fetches it over
   `sfd-gitd` with `GIT_SSH_COMMAND` and the same agent, and computes the
   diff, the lines and the commits with the `vcs` package that mrman already
   has. The head SHA and the base SHA come from the fetch, because the read
   model names only branches.
4. **A write is done when the gateway admits it.** `CreateReview` returns
   after each 202. The driver then waits, with a bound, until the read model
   shows the new rows, so that a reload of the TUI shows them. A timeout is
   not an error: the event is in the log.
5. **A review is not atomic.** `Capabilities.AtomicSubmit` is false. Each
   comment is one event; a failure part way gives a `PartialFailure`, as
   for Azure DevOps.
6. **New optional interfaces, as `ThreadResolver` is today:**
   - `Advisor`: `PostAdvisory` (one method for the four forms: finding,
     summary, withdrawal and resolution) and `ListFindings` (kind 30010).
   - `Waiver`: `Waive`, of a fingerprint or of the review of a head (kind
     30019), for a maintainer.
   One method for each kind keeps the interface the same as the CLI, which
   takes one JSON advisory (`review advise --input`).
   The other four drivers do not implement them. Vizzini keeps its comments
   with markers on those forges (PLAN v4 Phase 4).
7. **The target is `sfd://<host>/<repository>#<number>`.** `[[forge.hosts]]`
   gets `forge = "sshadowforge"`, `api_base` (the gateway, for example
   `https://forge.example:8480`), `ssh_address` (`sfd-gitd`, for example
   `forge.example:23231`) and `key_file`. The slug prefix is `sfd`. A remote
   URL `ssh://…:23231/<repo>.git` on a configured `ssh_address` resolves to
   the host.

## The map of the Forge interface

| Method | sshadowforge |
|---|---|
| `ListPullRequests` | `GET /v1/repos/{repo}/pulls` (**forge gap 1**) |
| `GetPullRequest` | `GET /v1/repos/{repo}/pulls/{number}`, then a fetch of `base_ref` and `head_ref` for the SHAs |
| `GetDiff`, `GetCommitRangeDiff`, `ListCommits` | git on the mirror: `merge-base`, `diff`, `log` |
| `FetchFileLines`, `FileLineCount` | `git show <sha>:<path>` on the mirror |
| `ListReviewThreads` | `GET /v1/items/{id}/threads`. A thread of an advisory shows the finding. `IsOutdated` is true when its anchor has an older head |
| `ListReviewSummaries` | The comments with no anchor, and the summaries of advisories |
| `ReviewMetadata` | `GET /v1/whoami` for the viewer, and the approvals (30004) with their head for `CommitScopedReviews` |
| `CreateReview` | 30003 with `anchor` for each inline comment, 30003 for the body, then 30004 for approve or request changes |
| `ThreadReplier.ReplyToThread` | 30003 with `reply_to` |
| `ThreadResolver.ResolveOwnThread` | On a thread whose root is an own advisory: 30010 with the form `resolution`. On an own thread of a person: 30003 with the tag `resolves` (forge gap 3, closed by ADR-0069 of the forge) |
| `SummaryEditor.EditOwnSummary` | No edit in an event log. Not implemented |

## Gaps on the forge side

1. **No list of pull requests with numbers.** `GET /v1/repos/{repo}/items`
   gives items with no number. The forge adds `GET /v1/repos/{repo}/pulls`
   (open by default, `?status=`), each row with its number, author and the
   refs. This is a change in sshadowforge: one commit on its own branch,
   with an ADR, before part 2 of this plan.
2. **No head commit in the read model.** The driver reads it from the
   fetch (decision 3). There is a race: a push after the fetch. The driver
   sends the head that it reviewed in each event (`head` tag), so the forge
   marks a finding on an old head as outdated.
3. **No resolved state of a thread of a person.** A finding has one (the
   agent resolves it). A thread of a person does not. `ThreadResolution` is
   false. The driver resolves only the threads of its own advisories
   (30010 `resolution`), which is what `vizzini-bot` needs; it refuses the
   others with `ErrorUnsupported`. Recorded as an issue in sshadowforge;
   not in this plan. **Closed 2026-12-05:** the forge added the tags
   `resolves` and `reopens` of kind 30003 (its PLAN v12, ADR-0069), and the
   driver resolves an own thread of a person with them (ADR-0006).

## Parts

Each part keeps `make check` green.

1. **Wire** (`internal/forge/sfdf/wire`): the event, its canonical form and
   ID, SSHSIG in two namespaces, the CloudEvent envelope, the signed-read
   header, the agent and the key-file signer. Tests: known vectors, and
   `ssh-keygen -Y verify` (skipped when `ssh-keygen` is not on the path).
2. **Config and targets:** the `sshadowforge` kind, the slug prefix `sfd`,
   `ssh_address` and `key_file` in `[[forge.hosts]]` (CUE schema and TOML),
   `sfd://` targets and remote URLs.
3. **Read driver** (`internal/forge/sfdf`): the gateway client with signed
   reads, the mirror, and each read method of `Forge`. Tests with an
   `httptest` gateway and a local git repository as the remote.
4. **Write driver:** `CreateReview`, `ReplyToThread`, `Advisor` and
   `Waiver`, with the wait for the read model.
5. **TUI and CLI:** the findings of a pull request in the TUI (severity,
   state, the fingerprint, the waivers), as the report of Vizzini today; a
   waiver with a reason for a maintainer. The JSON CLI for agents gets
   `mrman review findings` (list), `mrman review advise` (a finding, a
   summary, a withdrawal or a resolution) and `mrman review waive`.
   `vizzini-bot` runs the CLI of mrman and does not import it, so `Advisor`
   must be on the CLI for PLAN v4 Phase 4. On a forge with no `Advisor`,
   the three commands fail with `unsupported`.
6. **Live test:** `TestLiveSshadowforge` (`internal/forge/sfdf`, the
   environment in `internal/livetest`), gated by `MRMAN_LIVE_SFD=<gateway>`:
   list, open, diff, a comment with an anchor, a reply, approve, a finding
   and a summary (as a machine with a key file), a resolution, and a waiver.
   The e2e of the forge (`SFD_E2E_MRMAN=<checkout of mrman>`) starts the
   stack and runs it on a second pull request, on Docker and Podman. A
   person certificate exists only in the lab of the forge, so the person
   signs with an enrolled key there and the machine reads; the lab part
   `mrman` runs the person with the certificate in the ssh-agent.
7. **Docs and wiki:** a page for the forge in `docs/`, the ADRs, and the
   issue closed.

## Adversarial review (2026-12-03)

- *"Does the gateway take an event of a person with no token?"* Yes:
  ADR-0028 of the forge (a person signs, ACP gives no token) and v3 Phase 4
  (person certificates). The lab part `person` of the forge proves a signed
  event and a signed read with a certificate.
- *"`vizzini-bot` imports mrman?"* No. It runs the CLI (`review add`,
  `submit`, `threads`, `resolve`, `reply`, `edit`). So part 5 adds the
  advisory commands to the CLI, and `review resolve` of an own finding maps
  to the form `resolution`. Without this, Phase 4 has no path to `Advisor`.
- *"`review edit` keeps the status comment of the bot current."* An event
  log has no edit. On this forge the bot writes a summary (30010) for each
  run instead; Phase 4 selects it by the `Advisor` capability.
- *"Can the driver use `go-git` for the mirror?"* mrman has `go-git`, but
  it has no SSH-agent certificate support that is tested here. The driver
  runs the git binary with `GIT_SSH_COMMAND`, as `sfd-gitd` users do. The
  `vcs` package already runs git.
- *"Is 85% coverage possible with SSH and git?"* The tests use a local
  bare repository as the remote (`file://`) and an in-process
  `golang.org/x/crypto/ssh/agent` keyring. Only the live test needs
  `sfd-gitd`.

## Risks

- **The canonical form must match byte for byte.** One wrong escape (Go
  escapes `<`, `>` and `&` by default) and the gateway refuses the event.
  The live test writes a body with each of them.
- **A person certificate expires after minutes.** The driver reads the
  agent for each signature and gives a clear error ("run acpctl login")
  when the agent has no certificate.
- **The cache of mirrors grows.** One bare mirror per repository, fetched
  with `--prune`; `mrman cache clean` removes them.
