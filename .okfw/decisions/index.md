# decisions

<!-- okfw:generated — maintained by okfw; edits here are overwritten -->

## Concepts

* [ADR-0001: mrman implements the wire format of sshadowforge and does not import it](adr-0001-mrman-implements-the-wire-format-of-sshadowforge-and-does-not-import-it--01a23f6dbd90.md) - The driver writes the NOSTR event, the SSHSIG and the CloudEvent itself, pinned to a golden vector of the forge, because the forge has no public Go package.
* [ADR-0002: The sshadowforge driver signs with the ssh-agent](adr-0002-the-sshadowforge-driver-signs-with-the-ssh-agent--01a23f6dc3b8.md) - A person signs events and reads with the person certificate of ACP in the ssh-agent; a machine uses a key file with an optional certificate and a token.
* [ADR-0003: The sshadowforge driver reads the diff from a git mirror](adr-0003-the-sshadowforge-driver-reads-the-diff-from-a-git-mirror--01a23f6dc3c3.md) - The query API of the forge has no diff and no files, so the driver keeps a bare mirror for each repository and fetches it over sfd-gitd.
* [ADR-0004: Advisor and Waiver are optional interfaces of a forge, on the CLI](adr-0004-advisor-and-waiver-are-optional-interfaces-of-a-forge-on-the-cli--01a23f6dc444.md) - Structured findings and waivers are two optional interfaces, as ThreadResolver is, and the JSON CLI exposes them because vizzini-bot runs the CLI.
* [ADR-0005: pr --json prints the capabilities, and review advise takes a list](adr-0005-pr-json-prints-the-capabilities-and-review-advise-takes-a-list--01a23fef8b86.md) - pr --json prints the forge and its capabilities, with three new kinds of forge; review findings names the viewer; review advise takes a JSON array with one grant check.
* [ADR-0006: The sshadowforge driver resolves an own thread of a person with the tag resolves](adr-0006-the-sshadowforge-driver-resolves-an-own-thread-of-a-person-with-the-tag-resolves--01a246603783.md) - ResolveOwnThread on SSHadowForge resolves an own thread of a person with a comment that has the tag resolves, reads the state of the thread, and refuses a forge that gives no state.

