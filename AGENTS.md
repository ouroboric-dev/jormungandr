# AGENTS.md: jormungandr

The loop: build, check and fix with attempts, backoff, budgets, feedback and escalation.

Follow the Yggdrasil invariants:
<https://github.com/ouroboric-dev/yggdrasil/blob/main/AGENTS.md#invariants>
This file only adds rules for this repo.

## This repo

- Build and test: `go test ./...`. Lint: `go vet ./...`.
- One test (OU-WI-10): `go test -run '^TestName$' ./pkg/` (add `/Sub$` after the test name for one subtest); the full run stays the CI verdict.
- Interfaces live in `gungnir`, never here (spec §1).
- Architecture: `docs/architecture.md`.

- Tasks: work starts with a tracker item. The lifecycle is in the umbrella's `docs/2-engineering/task-tracker.md`;
  file and claim items with the `write-task` skill, through `scripts/beads.sh`.

## Standards

This repo obeys these standards, merged from the top down. A lower one may add or tighten, never loosen.

1. [Ouroboric](https://github.com/ouroboric-dev/ouroboric/blob/main/standards/README.md)
2. [Yggdrasil](https://github.com/ouroboric-dev/yggdrasil/blob/main/standards/README.md)
