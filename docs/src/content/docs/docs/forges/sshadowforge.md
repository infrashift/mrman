---
title: SSHadowForge
description: Review pull requests on SSHadowForge, the event-sourced forge on SSH — signing with an ACP certificate, the gateway and sfd-gitd, structured findings and waivers.
sidebar:
  order: 7
---

:::caution[Experimental]
The driver passes a live run against a stack of the forge that the forge's
end-to-end test starts on Docker and on Podman. It has not been used on a
long-running installation yet. See [support
levels](../../reference/forge-capabilities/#support-levels).
:::

[SSHadowForge](https://github.com/infrashift/sshadowforge) keeps each change
as a signed event in a log. A review in mrman becomes a set of events: a
comment for each inline comment and for the body, and an approval of the
head. mrman signs each event itself with an SSH key, as `git` signs a commit.

## Configure the host

```toml
# ~/.config/mrman/config.toml
[[forge.hosts]]
host = "forge.mycorp.com"
forge = "sshadowforge"                   # or "sfd"
api_base = "https://forge.mycorp.com:8480"  # the gateway (required)
ssh_address = "forge.mycorp.com:23231"      # sfd-gitd, for the diff (required)
# signing_key = "~/.ssh/id_ed25519.pub"     # which key of the ssh-agent signs
# ca_file = "/etc/ssl/corp-root.pem"
```

| Field | Meaning |
|---|---|
| `api_base` | The URL of the gateway. mrman reads and writes through it. |
| `ssh_address` | `host:port` of sfd-gitd. mrman fetches the branches over SSH into a mirror. |
| `signing_key` | For a person: the key in the ssh-agent that signs. Leave it out, and a certificate in the agent signs. |
| `key_file` | For a machine: the private key file that signs. Its `<key_file>-cert.pub` is used when it exists. |
| `token`, `token_cmd` | For a machine only: the bearer token of the machine. A person has no token. |

### A person

A person has no token for the forge. mrman signs each event and each read with
the **person certificate** that `acpctl login` puts in the ssh-agent. The
agent is read again for each signature, so a new login while mrman runs is
used at once.

A plain SSH key that ACP knows can sign events, but the gateway refuses it
for a read: only a certificate signs a read. Run `acpctl login` when mrman
reports *"a read needs a person certificate of ACP or a token"*.

### A machine

A machine, such as an agent that reviews, signs with `key_file` and reads
with its bearer token (`token` or `token_cmd`).

### The host key of sfd-gitd

mrman runs `ssh` with `BatchMode=yes`. The host key of sfd-gitd must already
be in your `known_hosts`: connect once with `ssh -p 23231 forge.mycorp.com`,
or add the key that the operator of the forge gives you.

## Open a pull request

```sh
mrman pr sfd://forge.mycorp.com/widget#12
mrman pr forge.mycorp.com/widget#12    # with the [[forge.hosts]] entry
mrman                                  # then Tab to Merge Requests
```

A repository of the forge has a name and no owner. The list of merge
requests shows the open pull requests, the highest number first.

mrman keeps a bare mirror of each repository under
`~/.cache/mrman/sfd/<host>/<repository>.git`. It fetches the branches when you
open a pull request, and takes the diff, the commits and the file contents
from the mirror. The base of the diff is the fork point of the head.

## What works, and where it differs

| | |
|---|---|
| Draft reviews | **—** the log has no hidden state |
| Approve | ✓ an approval names the head commit |
| Request changes | **—** see below |
| Review summaries | ✓ comments with no anchor, and the summaries of agents |
| Review threads | ✓ |
| Thread resolution | ✓ — see below |
| Multi-line comments | ✓ |
| Per-commit range diff | ✓ from the mirror |
| Atomic submit | **—** one event for each comment |
| Review-requested filter | **—** |
| Commit-scoped reviews | **—** |

### Request changes

The forge has no state "changes requested". Its disposition `rejected` closes
the pull request, which is not what a reviewer means. mrman refuses
**Request changes** before it writes anything: comment, and leave the approval
out.

### A submit is not atomic

Each comment is one event. If the gateway refuses a comment after it admitted
the first one, mrman reports a partial submit and names the comments that
were written, as on GitLab. After a submit, mrman waits up to 10 seconds
until the read model shows the new comments. If it does not, the comments are
still in the log, and a reload shows them.

### Thread resolution

The forge has a state for the **finding** of an agent: open, resolved,
withdrawn, waived or outdated. It also has a state for the thread of a
person: open or resolved. The author of the thread and the author of the pull
request can resolve and reopen it (the forge's ADR-0069). So:

- A thread that starts with a finding shows the state of the finding. A
  resolved, withdrawn or waived finding shows as resolved; an outdated one as
  outdated.
- A thread that starts with a comment of a person shows its own state.
- `mrman review resolve` resolves a thread that **your own identity**
  started. On a finding it writes a resolution for the head. On a comment it
  writes a comment with the tag `resolves`, with your reply as its body.
- A resolution with no reply does not show as a comment, as on the other
  forges.
- An SSHadowForge older than PLAN v12 gives the thread of a person no state.
  There, `mrman review resolve` refuses that thread as not supported.

## Findings, summaries and waivers

An agent, such as `vizzini-bot`, writes **advisories**: findings on lines,
with a severity, a category and a fingerprint, and one summary for each run.
A maintainer who is not the author can **waive** a finding by its
fingerprint, or the review of one head, with a reason.

**In the TUI**, when you give no `--vizzini-report`, mrman loads the findings
of the head into the [Vizzini findings](../../guides/vizzini-findings/) view:
markers on the lines, `F` to the next finding, `f` to read it, `p` to copy it
into a draft. The header reads `forge findings · risk N · K findings`. Each
finding shows its state, its subject and its fingerprint. A waived finding
shows who waived it and why.

```
:waive a test value, not a secret
```

waives the most severe finding on the cursor line (or in the open peek) with
that reason. The forge refuses it when you are the author, or not a
maintainer.

**From the command line**, for agents:

```sh
mrman review findings --session <slug>
mrman review advise   --session <slug> --input @advisories.json --grant-policy policy/
mrman review waive    --session <slug> --fp v1:0f3a… --reason "a test value"
```

`review advise` takes one advisory or a list, checked once by the grant
policy. See the [CLI reference](../../reference/cli/#review-findings). On the
other forges these commands report that structured findings are not
supported: there, Vizzini writes ordinary comments with markers.
`vizzini-bot` finds out which by the capability `structured_findings` of
`mrman pr --json`.
