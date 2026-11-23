# CLAUDE.md — mrman

## Purpose
mrman is a terminal code-review tool and a JSON CLI for agents. It submits
reviews to GitHub, GitLab, Azure DevOps (Services and Server) and Forgejo.
Vizzini's vizzini-bot does all of its forge work through mrman.

## Layout
- `main.go` is a thin entry point. All logic is in `internal/`.
- `charmkit/` is a nested Go module with its own `charmkit/vX.Y.Z` tags.
- `docs/` is the Astro Starlight site, deployed to GitHub Pages.
- `.okfw/` is the project wiki (see below).

## Gates
Run after every code change. Do not report or commit work while a gate fails.
- `make check`: fmt, vet, lint, tests, the 85% coverage gate, and charmkit.
- `make docs-build` when `docs/` changes.
- `okfw validate --all && okfw validate --okf` when `.okfw/` changes.

## Rules
1. **Pull requests only.** Work on a branch. `main` changes only through a
   pull request with green CI.
2. **Test integrity.** Do not weaken or delete tests to make a gate pass.
3. **Releases are tags on `main`.** `git tag vX.Y.Z && git push origin vX.Y.Z`
   runs `.github/workflows/release.yml`. Ask before you tag or push.
4. **Wiki and docs stay in sync.** Record each design decision as an ADR in
   `.okfw/decisions/`. File bugs and design debt as issues in `.okfw/issues/`.
   Update `docs/` for delivered features. Conventions: the *Wiki conventions*
   guide in `.okfw/`.

<!-- BEGIN okfw -->
## Project knowledge base (okfw)

mrman keeps a local-first OKF wiki in `.okfw/`: markdown concepts with
YAML frontmatter, linked to each other. The files are the whole database —
search and the link graph are computed from them on demand, so there is no
index to build and nothing to sync. Each directory's `index.md` is generated
and gives a cheap overview before you open anything (OKF section 8).

- **Search before you derive.** `okfw search "<query>"` / `okfw_search`. The
  wiki holds what the code does not say — why things are built the way they
  are, what was considered and rejected, dependency and security findings,
  operational context, open work. Check it before explaining a design,
  assessing risk, or running an analysis someone may already have recorded and
  adjudicated.
- **Browse top-down.** Each directory's `index.md` lists its concepts with
  their descriptions (`okfw_read {"ref":"<dir>/"}` over MCP). Open only what fits.
- **Search before you write**, too, so a new concept links to what already
  exists instead of duplicating it.
- **Link actively** — `[Title](/dir/file.md)` from the wiki root; any other
  path is relative to the linking file. Links are what makes the wiki more
  than a folder.
- **One idea per concept**, with a one-sentence `description`.
- **Use `okfw move` / `okfw delete`, never `mv` / `rm`.** `move` repairs every
  link to the concept and its own relative links, and both keep the `index.md`
  listings current; the shell commands break the links and leave the listings
  stale.
- **`status` is the OKF lifecycle field** (`draft`/`stable`/`deprecated`), not
  task state. Mark superseded knowledge rather than deleting it, naming the
  replacement with `--superseded-by`; `okfw search --current` follows it.
- **Custom metadata goes in `x-<producer>-<name>` keys** — the schema is
  closed and rejects any other unrecognized key.
- Don't edit `index.md` or `log.md`; okfw generates them.

Results are capped and say so: `truncated`, or `… N more`, means you did not
see everything — raise the limit or page with `--offset`/`"offset"`.

`okfw mcp` serves all of this as MCP stdio tools named `okfw_*`.
<!-- END okfw -->
