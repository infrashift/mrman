---
title: CLI Reference
description: Every mrman flag and subcommand — the TUI entry points, the pr/mr targets, and the review JSON surface agents use.
---

```
mrman [flags]              # the TUI
mrman tui [flags]          # explicit, identical
mrman pr <target>          # review a merge request
mrman mr <target>          # alias of pr
mrman diff <old> <new>     # review the difference between two paths
mrman review <subcommand>  # non-interactive JSON surface
```

`mrman --version` prints the build; `mrman --help` and `-h` work at every level.

## TUI flags

These are persistent flags on the root command, so they apply to `mrman`,
`mrman tui` and `mrman pr`.

| Flag | Default | Meaning |
|---|---|---|
| `-r`, `--revisions <range>` | — | Commit range or revset to review (backend-specific syntax) |
| `-w`, `--working-tree` | false | Review working-tree changes, skipping the selector |
| `-p`, `--path <prefix>` | — | Filter the diff to a file or directory prefix |
| `--file <path>` | — | Review a file or directory with no VCS involved (to compare two of them, see [`mrman diff`](#mrman-diff-old-new)) |
| `-A`, `--all-files` | false | Pristine mode: annotate every tracked file (git only) |
| `--theme <name>` | — | Bundled theme name, or a file in `themes/` |
| `--appearance <mode>` | — | `light`, `dark` or `system`, used when no explicit theme |
| `--patch <file>` | | Review a `.patch`, `.diff` or mbox file with no repository ([guide](../../guides/patches/)) |
| `--patch-strip <n>` | `-p1` convention | Leading path components to strip from a patch, like `patch -p<n>`; unset means the usual `a/`, `b/` prefix |
| `--stdout` | false | Export review markdown to stdout instead of the clipboard |
| `--repo-url <url>` | — | Override the forge repository for MR operations |
| `--forge <kind>` | — | Forge for ambiguous targets: `github`, `gitlab`, `azuredevops`, `forgejo` |
| `--json` | false | Open the merge request headlessly and print its session as JSON |
| `--vizzini-report <file>` | — | Show the findings of a Vizzini review (`pr-review --format json`) on the diff ([guide](../../guides/vizzini-findings/)) |
| `--auto[=events]` | — | Authorize agent submission for this session (see below) |

### Mutually exclusive combinations

mrman rejects these rather than picking a winner:

- `--file` with `--working-tree`, or with `--all-files`
- `--all-files` with `--path`, `--revisions` or `--working-tree`
- `mrman diff` with `--file`, `--patch`, `--patch-strip`, `--all-files`,
  `--path`, `--revisions` or `--working-tree` — a comparison is its own review
  target, with no repository to filter, revise or compare against
- `--file` with `--path` or `--revisions`
- `--patch` with `--file`, `--all-files`, `--path`, `--revisions` or
  `--working-tree`
- **`--json` with `--auto`** — load-bearing, so that a command an agent can run
  can never issue a grant

Two flags are accepted more widely than they act: `--json` does something only
under `mrman pr` (on a local review it is ignored), and `--auto` records a grant
only for a merge request — on a local review there is nothing an agent could
submit, so it is inert. Under `mrman review` both are refused, like every TUI
flag. `mrman tui pr <target>` and `mrman tui mr <target>` are
accepted as spellings of `mrman pr`.

Passing any TUI flag to `mrman review` is also a hard error:

```
TUI options cannot be used with `mrman review` (--theme)
```

### `--auto`

Authorizes an agent to submit reviews for the session this TUI opens. It
requires an interactive terminal and cannot be combined with `--json`.

```sh
mrman pr 1 --auto                        # grants comment + draft
mrman pr 1 --auto=comment,draft,approve  # explicit set
```

Valid events: `comment`, `approve`, `request-changes`, `draft`, `resolve`,
`reply`, `edit`, `advise` and `waive`. A bare `--auto`
grants `comment` and `draft` only — approval is what gets code merged, so it is
never in the default set. `--auto=` with an empty list is an error telling you
to omit the flag instead.

Full behavior: [the submit interlock](../../guides/agents/#the-submit-interlock).

## `mrman pr <target>` / `mrman mr <target>`

Exactly one target argument. `mr` is a pure alias, provided because "merge
request" is the right word on GitLab.

| Form | Example |
|---|---|
| Bare number | `125` (needs a checkout mrman can resolve) |
| Coordinate | `owner/repo#125`, `owner/repo!125` |
| Host-qualified | `github.com/owner/repo#125` |
| GitLab subgroups | `gitlab.com/group/sub/project!42`, or `group/sub/project!42` from a GitLab checkout or with `[forge] default = "gitlab"` |
| Azure DevOps | `dev.azure.com/org/project/repo#7`, or `project/repo#7` in an ADO checkout |
| URL | Any supported forge's merge-request web URL — `/pull/N`, `/pulls/N`, `/-/merge_requests/N` or `/pullrequest/N`, including one copied from a tab (`/pull/N/files`, `/-/merge_requests/N/diffs`) |

A coordinate's first segment is read as a host only when it looks like one
(it contains a dot or a port, is `localhost`, or is listed in
`[[forge.hosts]]`). A GitLab group whose name contains a dot therefore needs
its host spelled out.

See [How MR Review Works](../../guides/merge-requests/#target-syntax) for the
resolution rules.

### `--json`

Opens the merge request without a terminal, saves its session, prints it and
exits. It is how an agent learns a review's slug.

```json
{"slug":"gh:github.com/owner/repo/pr/7","kind":"pr","path":"/home/me/.local/share/mrman/reviews/sessions/...json",
 "repo":"owner/repo","number":7,"title":"...","head_sha":"...","base_sha":"...",
 "file_count":11,"read_only":false,"forge":"github","capabilities":{"draft_reviews":true,"approve":true,…},
 "granted_events":[]}
```

`granted_events` is always empty: a command an agent can run cannot
authorize anything. `read_only` is true for a closed or merged merge request.
`forge` is the kind of the forge (`github`, `gitlab`, `forgejo`,
`azure_devops`, `sshadowforge`), and `capabilities` holds the fields of the
[capability table](../forge-capabilities/#the-table) in snake case, so an
agent picks its behaviour by what the forge can do rather than by the URL.
Three of them say what kind of forge it is: `structured_findings`
(SSHadowForge), `thread_dispositions` and `summary_threads` (Azure DevOps).

With `--vizzini-report`, the output gains a `vizzini` object containing:
- `report`
- the `risk_score`, `base_risk_score` and `model_risk_score` scores
- `auto_approve` and `summary`
- `stale` and `unanchored` (findings in files outside the diff)
- the `findings` as Vizzini wrote them

A report that cannot be read is an error here, while the TUI only warns.

## `mrman diff <old> <new>`

Exactly two path arguments, in `diff(1)` order. Both must be files, or both
directories; mixing the two is an error. Neither needs to be in a repository.

```sh
mrman diff vendor-1.2.0/ vendor-1.3.0/
mrman diff staging/config.yaml prod/config.yaml
```

It is a subcommand rather than a flag because it has to be: no flag can take
two values, and the root command cannot accept bare positional arguments.

Directories are paired by each file's path relative to its root, walked the
same way `--file <dir>` walks one, so `.gitignore` is honoured. Whatever is
left over is matched for renames — exactly first, then by similarity, as
`git diff` does — and anything still unpaired is an addition or a deletion.

The session is identified by the two paths rather than by their contents, so
editing either side and reopening resumes the same review. See [Reviewing two
versions of the same thing](../../guides/local-review/#reviewing-two-versions-of-the-same-thing).

## `mrman review`

The agent integration surface. Every subcommand prints JSON. `--repo` is a
persistent flag: a checkout path (which also surfaces the MR sessions belonging
to that checkout's `origin`) or a forge coordinate.

### `review list`

```sh
mrman review list                       # this checkout's sessions
mrman review list --repo owner/repo
mrman review list --repo https://github.com/owner/repo/pull/7
mrman review list --all
```

| Flag | Meaning |
|---|---|
| `--repo <selector>` | Checkout path, forge coordinate (`owner/repo`, `host/owner/repo`), PR URL, or PR slug |
| `--all` | Every session, ignoring `--repo` |

Without `--repo`, the selector is the current directory. Outside a checkout
with an `origin` remote that would match nothing, so `review list` then lists
every session and notes it on stderr. A coordinate matches sessions on any
host; owners and repository names compare case-insensitively.

Each row carries `slug`, `kind` (`local` or `pr`), `path`, `updated_at`,
`comment_count`, `reviewed_count`, `file_count`, `anchor`, `active` and
`granted_events`.

### `review add [comment]`

```sh
mrman review add --session <slug> \
  --target-file src/x.go --line 42 --side new \
  --type issue --username "Claude" "This leaks the file handle."
```

| Flag | Default | Meaning |
|---|---|---|
| `--session <slug>` | — | **Required.** Session slug or path |
| `--input <json>` | — | JSON payload, `@file`, or `-` for stdin |
| `--type <id>` | `none` | Comment type id |
| `--target-file <path>` | — | File path for file and line comments |
| `--line <n>` | — | Line number for a line comment |
| `--end-line <n>` | — | End line for a range comment |
| `--side <old\|new>` | `new` | Diff side |
| `--username <name>` | config `username`, else `user` | Comment author |

A comment argument **or** `--input` is required. Scope follows from what you
pass: `--target-file` with `--line` is a line comment, `--target-file` alone is
a file comment, neither is a review-level comment.

`--username` falls back to the `username` setting from your config file, the
same value the TUI stamps, so a comment you add from the shell is attributed to
you without repeating the flag. Pass it explicitly to write as someone else —
which is what an agent should do, so its findings stay distinguishable from
yours.

Structured input target types: `review`, `file`, `line`, `line_range`.

```sh
mrman review add --session <slug> --username "Claude" --input - <<'JSON'
{"target": {"type": "line", "file": "main.go", "line": 12, "side": "new"},
 "type": "issue", "content": "Unchecked error."}
JSON
```

The JSON payload accepts a few spellings of the same thing: `type` or
`comment_type`; `username` or `author`; `target.type` or `target.kind`; and
`line_range` or `range` for a multi-line target.

### `review comments`

Aliased as `review get`.

```sh
mrman review comments --session <slug>
```

`--session` is required. Each comment carries `id`, `location`, `path`,
`start_line`, `end_line`, `side`, `comment_type`, `lifecycle_state`,
`created_at`, `author` and `content`.

### `review watch`

Streams newline-delimited JSON until the session is submitted or closed.

```sh
mrman review watch --session <slug> --timeout 600
```

| Flag | Default | Meaning |
|---|---|---|
| `--session <slug>` | — | **Required** |
| `--timeout <sec>` | `0` | Stop after N seconds; `0` waits indefinitely |
| `--interval <ms>` | — | Poll interval; defaults to `review_watch_interval_ms` |
| `--since <id>` | — | Resume after this comment id instead of sending a snapshot |

Events: `snapshot`, `comment_added`, `comment_changed`, `comment_removed`,
`submitted`, `closed`. A `closed` event carries a `reason`: `tui_exited` (a
TUI held the session and has quit), `timeout`, or `canceled` (the watch got
SIGINT/SIGTERM). A session no TUI ever held — one opened headlessly by an
agent — is never reported as `tui_exited`, whatever else is open.

### `review submit`

```sh
mrman review submit --session <slug> --event comment --username "Claude"
```

| Flag | Default | Meaning |
|---|---|---|
| `--session <slug>` | — | **Required** |
| `--event <event>` | `comment` | `comment`, `approve`, `request-changes`, `draft` |
| `--username <name>` | — | Author recorded on submit |
| `--grant-policy <dir>` | — | Authorize by this committed garmr policy instead of a human grant ([unattended submit](../../guides/agents/#unattended-submit-a-committed-policy-instead-of-a-person)) |
| `--grant-namespace <ns>` | `mrman` | Policy namespace for `--grant-policy` |
| `--garmr <path>` | `garmr` | The garmr binary that evaluates the policy |
| `--run-id <id>`, `--agent <name>` | — | The caller's run and tool, recorded with the authorization |

Requires the session's agent-submit grant, or with `--grant-policy` an allow from the policy. Without one, it prints a refusal as
JSON on stdout and exits `1`:

```json
{"error":"agent_submit_not_permitted","reason":"no_grant","requested_event":"comment",
 "granted_events":[],"message":"..."}
```

`reason` is `no_grant`, `grant_expired` or `event_not_granted`.

On success it prints one JSON object and exits `0`:

```json
{"submitted":true,"event":"comment","review_id":"...","url":"...","state":"COMMENTED",
 "inline_count":2,"omitted_count":0,"moved_to_body":1,"locked_comments":3}
```

GitLab and Azure DevOps post comments one at a time, so a submit there can
stop partway. Then `submitted` is `false`, `inline_count` counts what the
forge accepted, `partial` says where it stopped, and the command exits `1`.
The comments that did not post stay local drafts; submitting again sends
exactly those.

```json
{"submitted":false,"event":"comment","state":"COMMENTED","inline_count":1,
 "omitted_count":0,"moved_to_body":0,"locked_comments":2,
 "partial":{"posted_inline":1,"unposted_inline":2,"failed_at":1,"error":"..."}}
```

### `review threads`

```sh
mrman review threads --session <slug>
```

Prints the pull request's review threads and its pull-request-level comments
as one JSON object. `threads` includes resolved and outdated threads, each
with its comments (root first), author, anchor and state. `summaries` lists
the comments on the pull request as a whole: review bodies on GitHub,
threads without a file on Azure DevOps, general notes on GitLab. Their `id`
is what `review edit --summary` takes. The command only reads; it needs no
grant.

```json
{"pr":"ado:dev.azure.com/org/proj/repo/pr/42","head_sha":"...","threads":[
 {"id":"7","path":"src/x.go","line":12,"side":"new","start_line":null,"is_resolved":false,
  "is_outdated":false,"comments":[{"id":"1","author":"vizzini-bot","body":"...","created_at":"...",
  "in_reply_to":"","url":""}]}],
 "summaries":[{"id":"9","author":"vizzini-bot","body":"...","state":"COMMENTED","created_at":"...","url":""}]}
```

On GitLab a general note is also a thread without a `path`, so it shows in
both lists.

With `--findings`, it prints the **findings view** instead: vizzini-bot's
threads only, each decoded from the hidden marker the bot writes (Vizzini's
`pkg/marker` format), so a developer agent never parses comment text.
People's threads are left out. A thread whose marker cannot be read is
listed under `malformed`, and the command still succeeds.

```json
{"pr":"...","head_sha":"...","findings":[
 {"thread":"7","path":"src/x.go","line":13,"start_line":12,"status":"open","outdated":false,
  "severity":"Major","category":"Security","title":"SQL built by concatenation",
  "body":"The name is concatenated into the query.","suggestion":"db.Query(\"… WHERE name = ?\", name)",
  "fingerprint":"v1:…","run":"…","head":"…","posted_start_line":12,"posted_end_line":14,"agent":"vizzini-bot",
  "replies":[{"id":"2","author":"dev-agent","body":"…","from_vizzini":false}]}],
 "malformed":[]}
```

- `status` is `open` or `resolved`. `disposition` gives the forge's own state where it has one, such as Azure DevOps' `won't fix`.
- `line` and `start_line` give where the thread sits now. `posted_*_line` give where the finding was posted, at `head`.
- On a reply, `from_vizzini` marks the bot's own comments, and `reply_to` the command an answer answers.

### `review resolve`

```sh
mrman review resolve --session <slug> --thread 7 --thread 9 --reply "Fixed in abc1234."
```

Resolves threads, first posting `--reply` in each when it is given. mrman
resolves only threads whose first comment **the token's own identity** wrote,
compared by the forge's account identity (the identity id on Azure DevOps, the
login on GitHub, the username on GitLab), never a display name. A bot can
close the discussions it opened and never a person's. A thread that is
already resolved is left alone.

| Flag | Default | Meaning |
|---|---|---|
| `--session <slug>` | — | **Required** |
| `--thread <id>` | — | **Required**, repeatable: forge thread ids from `review threads` |
| `--reply <text>` | — | Comment posted in each thread before it is resolved |
| `--grant-policy`, `--grant-namespace`, `--garmr`, `--run-id`, `--agent` | | As for `review submit`; the policy sees event `resolve` and the thread count |

It needs a human grant that names `resolve` (`mrman pr <target>
--auto=comment,resolve`), or an allow from `--grant-policy`. Refusals print as
for `review submit`. On completion it prints:

```json
{"resolved":["7"],"already_resolved":[],"failed":[{"thread":"9","error":"..."}]}
```

and exits `1` when `failed` is not empty. Supported on GitHub (and GitHub
Enterprise Server), GitLab and Azure DevOps; Forgejo, Gitea and Codeberg report
that resolving is not supported. Thread ids are what `review threads` prints:
a review thread node id (`PRRT_…`) on GitHub, a discussion id on GitLab, a
thread number on Azure DevOps. On GitLab a single comment that was never
started as a thread cannot be resolved, and is reported as failed.

On SSHadowForge, the thread id is the event id of the first comment or
finding of the thread, and mrman resolves only a thread that the identity of
the key started. On a finding of an agent, the resolution is an advisory for
the head, and `--reply` is its body, not a comment of its own: an agent has
the relation `agent`, which writes advisories and not comments. On a thread of
a person, the resolution is a comment with the tag `resolves`, and `--reply`
is its body. An SSHadowForge older than its PLAN v12 has no state for the
thread of a person, so that thread is reported as failed there.

### `review reply`

```sh
mrman review reply --session <slug> --thread 7 --parent 12 "The answer."
mrman review reply --session <slug> --thread 7 --input @answer.md
```

Posts a reply into an existing thread, under comment `--parent` (default:
the thread's first comment). A reply only adds a comment, so it is not
limited to threads the token started. A bot answering a `/vizzini` command
in someone's thread uses it. GitHub and GitLab threads are flat, so there
`--parent` is accepted and ignored: the reply joins the thread.

| Flag | Default | Meaning |
|---|---|---|
| `--session <slug>` | — | **Required** |
| `--thread <id>` | — | **Required**: the forge thread id, from `review threads` |
| `--parent <id>` | the root comment | The comment answered (Azure DevOps; ignored on GitHub and GitLab, whose threads are flat) |
| `--input <@file\|->` | — | Read the body from a file or stdin, instead of the argument |
| `--grant-policy`, `--grant-namespace`, `--garmr`, `--run-id`, `--agent` | | As for `review submit`; the policy sees event `reply` and one comment |

It needs a human grant that names `reply`, or an allow from
`--grant-policy`. It prints `{"thread":"7","comment_id":"55"}`, where
`comment_id` is in the form `review threads` reports for comments (a `PRRC_…`
node id on GitHub, a note number on GitLab, a comment number on Azure
DevOps). Supported on GitHub (and GitHub Enterprise Server), GitLab and Azure
DevOps; Forgejo, Gitea and Codeberg report that replying is not supported.

### `review edit`

```sh
mrman review edit --session <slug> --summary 9 "Reviewed through abc1234."
mrman review edit --session <slug> --summary 9 --input @status.md
```

Replaces the body of a pull-request-level comment. mrman edits only comments
**the token's own identity** wrote, compared by account identity as for
`review resolve`. A bot can keep its own status comment current and never
change a person's words. A comment anchored to a file is refused.

| Flag | Default | Meaning |
|---|---|---|
| `--session <slug>` | — | **Required** |
| `--summary <id>` | — | **Required**: the comment's id, from `summaries` in `review threads` |
| `--input <@file\|->` | — | Read the body from a file or stdin, instead of the argument |
| `--grant-policy`, `--grant-namespace`, `--garmr`, `--run-id`, `--agent` | | As for `review submit`; the policy sees event `edit` and one comment |

It needs a human grant that names `edit`, or an allow from `--grant-policy`.
Refusals print as for `review submit`. It prints `{"summary":"9"}`. The id is
a review node id (`PRR_…`) on GitHub, a discussion id on GitLab and a thread
number on Azure DevOps. Supported on GitHub (and GitHub Enterprise Server),
GitLab and Azure DevOps; Forgejo, Gitea and Codeberg report that editing is
not supported.

### `review findings`

```sh
mrman review findings --session <slug>
```

Prints the structured findings of the head of the pull request: each finding
and summary of an agent, with its state, and the waivers of maintainers.
`viewer` is the subject that mrman acts as, so an agent can tell its own
findings from those of others. It only reads. Supported on SSHadowForge; the other forges report that
structured findings are not supported.

```json
{"pr":"sfd://forge.mycorp.com/widget#12","viewer":"acp/agent:vizzini-bot","head":"9f2c…","findings":[{"id":"…","subject":"acp/agent:vizzini-bot","form":"finding","head":"9f2c…","run":"r1","path":"a.go","start":3,"end":5,"side":"new","severity":"major","category":"Security","fp":"v1:0f3a…","state":"open","body":"…","created_at":"…"}],"waivers":[]}
```

`state` is `open`, `resolved`, `withdrawn`, `waived` or `outdated`.

### `review advise`

```sh
mrman review advise --session <slug> --input @finding.json --grant-policy policy/ --agent vizzini-bot
```

Writes advisories of an agent. `--input` is `@file` or `-` (stdin): a JSON
object with a `form` and the fields of that form, or a JSON array of up to
500 of them:

| Form | Fields |
|---|---|
| `finding` | `head`, `path`, `start_line`, `end_line`, `side`, `severity` (`critical`, `major`, `minor`, `trivial`), `category`, `fp`, `run`, optional `supersedes` |
| `summary` | `head`, `run`, `verdict` (`clean`, `findings`, `failed`), `risk` (0 to 100) |
| `withdrawal` | `target`: the id of an own finding |
| `resolution` | `target`, `head` |

Each form also takes `confidence` (`high`, `medium`, `low`), `basis` (what the
advisory rests on) and `body`. The forge checks the contract and refuses a
withdrawal or a resolution of an advisory of another subject.

It needs a human grant that names `advise`, or an allow from
`--grant-policy` (the policy sees event `advise`, and `comments` counts the
advisories). For one object it prints `{"id":"<event id>","form":"finding"}`.

An array is checked once and written in order. mrman stops at the first
advisory that the forge refuses, and prints what it wrote:

```json
{"posted":[{"id":"…","form":"finding"}],"failed_at":1,"error":"…"}
```

and exits non-zero. Put a summary last, so that it records a head only when
every finding before it is written. Supported on SSHadowForge only.

### `review waive`

```sh
mrman review waive --session <slug> --fp v1:0f3a… --reason "a test value, not a secret"
mrman review waive --session <slug> --head 9f2c… --reason "a hotfix; the review follows"
```

Waives a finding by its fingerprint, or the review of one head, with a
reason. The forge refuses the author of the pull request, and a person who is
not a maintainer.

| Flag | Default | Meaning |
|---|---|---|
| `--session <slug>` | — | **Required** |
| `--fp <fingerprint>` | — | The fingerprint of the finding; or |
| `--head <commit>` | — | the head whose review to waive. Give exactly one. |
| `--reason <text>` | — | **Required** |
| `--grant-policy`, `--grant-namespace`, `--garmr`, `--run-id`, `--agent` | | As for `review submit`; the policy sees event `waive` |

It needs a human grant that names `waive`, or an allow from
`--grant-policy`. It prints `{"id":"<event id>"}`. Supported on SSHadowForge
only.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Done |
| `1` | A runtime failure (`error: ...` on stderr), or from `review submit` / `review resolve` / `review reply` an interlock refusal or a partial result, both reported as JSON on stdout |
| `2` | The command line did not parse |

## Environment

| Variable | Read for |
|---|---|
| `GITHUB_TOKEN`, `GH_TOKEN` | `github.com` |
| `GH_ENTERPRISE_TOKEN` | Other GitHub hosts |
| `GITLAB_TOKEN` | `gitlab.com` |
| `AZURE_DEVOPS_EXT_PAT` | `dev.azure.com`, `*.visualstudio.com` |
| `FORGEJO_TOKEN`, `CODEBERG_TOKEN` | `codeberg.org` |
| `EDITOR` | `:edit` |
| `TMUX`, `SSH_TTY`, `ZELLIJ` | Clipboard: any of these selects OSC 52 (via `tmux load-buffer` under tmux) |
| `XDG_SESSION_TYPE` | Clipboard on Linux desktops: `wayland` → `wl-copy`, `x11` → `xclip` |

Token variables are host-scoped on purpose: `GITHUB_TOKEN` is read only for
github.com, and `GH_ENTERPRISE_TOKEN` only for hosts you have listed under
`[[forge.hosts]]`. A host mrman merely *guessed* the forge for — a merge
request URL on an unfamiliar domain, a remote whose hostname happens to
contain "github" — is connected to without any credential, and mrman says so.
Listing the host is what turns authentication on.

## Paths

| Path | Holds |
|---|---|
| `~/.config/mrman/config.toml` | [Configuration](../configuration/) |
| `~/.config/mrman/themes/` | [Local themes](../themes/) |
| `~/.config/mrman/templates/` | [Templates](../templates/) (by convention) |
| `~/.local/share/mrman/reviews/` | Saved sessions (`sessions/<repo>@<what>-<hash>.json`), owner-only: directories 0700, files 0600 |
| `~/.local/share/mrman/reviews/index.json` | The session manifest; rebuilt from the session files if lost |
| `~/.local/share/mrman/reviews/active_sessions.json` | Which sessions live TUIs hold, and any agent-submit grant |
| `~/.local/share/mrman/reviews/.mrman.flock` | Kernel lock (flock, or LockFileEx on Windows) around store writes; released automatically when its holder exits |
| `~/.local/share/mrman/reviews.bakN/` | A pre-1.0 layout moved aside on first run, announced on stderr |
| `<repo>/.mrmanignore` | Per-repository ignore rules |

`$XDG_CONFIG_HOME` and `$XDG_DATA_HOME` are honored if set.

## Live test environment variables

Not part of the CLI, but useful to know they exist:

| Variable | Effect |
|---|---|
| `MRMAN_LIVE_PR=<target>` | Enables the opt-in tests against a real merge request; any target `mrman pr` takes |
| `MRMAN_LIVE_SUBMIT=1` | Additionally allows the tests that post a real review |
| `MRMAN_LIVE_READONLY_TOKEN` | A `read_api` token for the GitLab test's read-only step |
| `MRMAN_LIVE_SFD=<gateway URL>` and `MRMAN_LIVE_SFD_*` | Enable the test of the SSHadowForge driver against a stack of the forge |

See [Testing Against a Real Forge](../../contributing/live-testing/).
