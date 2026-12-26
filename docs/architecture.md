---
title: Jormungandr architecture
status: draft
date: 2026-10-12
related: [https://github.com/ouroboric-dev/yggdrasil/blob/main/docs/2-engineering/specs/2026-10-11-yggdrasil-v0-spec.md, https://github.com/ouroboric-dev/yggdrasil/blob/main/docs/2-engineering/plans/2026-10-16-yggdrasil-v0-phase-4/tasks.md]
style: reference
---

# Jormungandr architecture

The loop: build, check and fix with attempts, backoff, budgets, feedback and escalation.

## Responsibilities

- Runs a bounded loop (`Run`): an implementer works, a ladder of checks and read-only reviewers judges
  the work, the findings that are still open go back to the next attempt, and after N attempts (3 by
  default) the loop escalates (spec §4.2, §7.3).
- Gives one attempt more, once, when the reviewers' first look comes on the last attempt and a blocking finding is
  open (spec §4.2, §7.3): every attempt before it failed a check or was lost, so the implementer never had an
  attempt to answer a reviewer. `State.FirstLook` is the attempt of the reviewers' first look, and `State.Extra` the
  attempt given beyond the bound; the detail of an `attempts-exhausted` escalation after it says so. `Extend` and
  `Reopen` keep both, so a loop whose reviewers looked before never gets it, and no loop gets it twice.
- Keeps the findings (`Book`). A failed check gives one finding per failure (ids `check-<name>-<12 hex>`, built by
  gleipnir): `CheckFailed` raises or reopens each and closes the open ones of that check it no longer reports;
  `CheckPassed` closes all of them. A finding closes only when its source confirms the fix: a check that
  passes, or a reviewer's report that carries proof, a `file:line` and the name of a check that passed.
  The implementer's claim never closes one (spec §4.6).
- Works on typed answers: `Steps.Implement` returns a `schema.Implement` (`ygg.implement/v1`) and
  `Steps.Review` a `schema.Review` (`ygg.review/v1`), which Odin has read and decoded. `AnswerInstructions`
  tells a session how to hand its answer back: the contract's fields, and its schema as one JSON document.
- Treats a reviewer's answer that can't be used as a failure, never a pass: an `*UnreadableError` from
  `Steps.Review`, a `blocked` report, or a report that drops a finding. It asks the reviewer once more, and
  then escalates (spec §4.6): as `reviewer-blocked`, with the reason, when the second answer was `blocked`,
  and as `reviewer-unreadable` otherwise. The escalation names the reviewer (`Outcome.Reviewer`).
- Asks the reviewers of an attempt side by side when the steps let it (`SideBySide`, change
  reviewers-side-by-side): every reviewer that has not looked at the attempt at once, each with its own open
  findings. Nothing in the state changes while they run. Their answers are then taken one by one in the graph's
  order, whatever order they came in, so the book and the ledger are those of the reviewers asked one after another.
  An answer that can't be used is asked again on its own, in that order. When a reviewer ends the round (a cap, a
  quota or an escalation), the later reviewers' answers are still taken, and the first reviewer in the graph's
  order that ended it decides the outcome. Any other error ends the round at once. Steps without `SideBySide` have
  their reviewers asked one after another.
- Ends the loop at once when the implementer answers `blocked`: it escalates as `implementer-blocked` with
  the reason, and no check or reviewer runs for that attempt.
- Does not judge work with a check that could not run (spec §9.5, §7.3): an outcome whose `Unavailable` names a
  service that did not answer raises no finding and uses no attempt. The loop asks for that check once more in
  the same attempt, and when it says so again it escalates as `check-unavailable`, with the check and the service
  (`Outcome.Check`, `Outcome.Service`). No later rung and no reviewer runs. The attempt stands at its ladder: a
  run of the loop after that starts the checks again on the same work, and the implementer does not run.
- Decides what a failed session means (`Classify`, `Retrier`): a transient failure is retried with a
  backoff and is not a loop attempt, an infrastructure failure stops it, and anything else counts as a loop attempt
  (spec §12). The run pauses because the provider takes no more requests for now (`QuotaError`), of which a used-up
  quota is one case.
- Settles a disputed finding with a check (`SettleDispute`): a dispute names a check of the loop and a test id,
  and holds only when that check ran in the attempt and its typed result lists the test among the tests that
  passed (`CheckOutcome.PassedTests`) and not among those that failed. One that holds overrules the finding
  (`Book.Overrule`); one that does not leaves it open and the next prompt says why (`FeedbackWith`); one that
  names a check the loop does not have escalates as `finding-disputed`, with both sides. A reviewer's repeat
  of an overruled claim reopens it only at another location or after the overruling check failed.
- Takes a person's overruling of a reviewer's finding (`Book.OverruleByPerson`, spec §4.6): the finding closes as
  overruled with the person's reason as proof, and the record and the change say a person did it
  (`OverruledByPerson`, `Change.ByPerson`). A check's finding is refused. The reviewer's repeat reopens it only at
  another location: no check overruled it, so no check's failure does.
- Bounds a reviewer's later look (`Book.ReviewLater`, spec §4.6). A look after a reviewer's first is a later
  look. When its report raises a finding the book does not hold, the loop asks Odin what changed since the
  attempt that reviewer last looked at (`Steps.Changed`: the changed lines of each file, `Changed`). Such a
  finding keeps its severity when it is a blocker, or lies in a changed line or within three lines of one
  (`Changed.Near`). Any other is recorded as minor, and its record and its change say what the reviewer gave
  (`Record.Given`, `Change.Given`), for the ledger line's note. It stays minor while its reviewer repeats it,
  also after it closed and came back; only a report that calls it a blocker lifts it. A finding of a first
  look, and one that was open before, are not changed. When Odin can't say what changed, the look is judged as
  a first look.
- Asks the budget before every session, so none starts over a cap (spec §7.4).
- Reopens a loop that passed when something after it refuses its work, such as the merge gate (spec
  §4.5): `Reopen` starts another attempt with the findings as they were, and `Refusal` is the text the
  next implementer prompt carries.

## How a loop runs

Each attempt has two phases. In `implement`, one fresh implementer session gets the open findings and
commits its work. In `ladder`, the checks run in order and stop at the first that fails; the reviewers
run only when every check passed, side by side or in order (`SideBySide`), their reports taken in order, and each is told what it reported before and which checks
passed. Every reviewer looks at such an attempt, whatever a reviewer before it found, so the next attempt
gets every finding at once (spec §9.5). The loop passes when no blocker or major finding is open after the
last of them. Its state (`State`) is plain data, saved at every boundary, so a stop for a cap or a quota, or
a crash, repeats no attempt and loses no finding. `State.Looked` holds, for each reviewer, the attempt it
last looked at: a round that stopped in its middle runs its checks again and asks only the reviewers that
have not answered in that attempt, and Odin reads it to say what each reviewer has seen.

## Steps and loops

The library's steps and loops are in `steps/` and `loops/`. The steps `proposal` and `change-spec` (change graph,
`ygg.proposal/v1` and `ygg.delta/v1`) are scratch planners that read a copy of the project in `project/`: `proposal`
turns a change request (`brief`) into a proposal and widens nothing, and `change-spec` turns the proposal into a delta
that names only leaves the project lists. The step `change-plan` (`ygg.plan/v1`) is a copy of `plan` that reads the
delta (`spec`), the proposal and `project/`; each task's `text` names the files and functions it changes, and it has no
`ui-design`. Its prompt differs from `plan`'s only in marked sections; `change_plan_test.go` fails on any other drift.

A change may touch several leaves, each merged on its own. `change-spec` then says in the delta's `notes` which leaf
relies on something new of another, and `conformance` reports a reliance that a delta does not name. `change-plan` gives
the plan `parts`, one for each leaf, with what each needs of the others; it sends none for one leaf or with no `spec`
(the graph `change-small`). Odin refuses `parts` in a graph whose `tasks` node does not ask for them. The implement
loops and their three reviewers declare `merged_files`, the files that the task's part needs of a leaf that is merged.
An Odin that has no provider for that input fails each of their sessions.

The steps `redesign-spec` (`ygg.spec/v1`), `redesign-conformance` (`ygg.conformance/v1`, a reviewer) and
`redesign-plan` (`ygg.plan/v1`) serve the rebuild of an existing product's screens; each reads `project/`.
`redesign-spec` writes a full spec of the product as it will be: what stays as the code has it, every screen of today
marked redesigned or removed, and each leaf as `umbrella.yaml` records it. Where the proposal asks, it changes stored data and
operations, and `redesign-plan` orders the API work to add, move the web app, then remove. For a standalone web app, one
whose leaf consumes nothing, it states that the product has no data of its own, and it may add a new read of an
outside API that the proposal asks for. `redesign-conformance` does not count a
statement of what the project already does as a deviation; it checks it against `project/`. `redesign-plan` is a copy
of `plan` that reads the spec, the proposal, `project/` and `ui-design`; its prompt differs from `plan`'s only in
marked sections, and `redesign_plan_test.go` fails on any other drift.

The step `web-spec` (`ygg.spec/v1`) is a scratch planner with the inputs of `spec`. It is the spec step of a product
that is only a web app: one leaf, `repos/web`, of `midgard-react`, that consumes nothing.

## What it does not do

It runs no session, no command and no git, and writes no ledger line. Odin gives it the `Steps` that
do, and it decides what comes next.

## Depends on

- Gungnir. Odin calls it.

## Source

The v0 engineering spec, §2.1, §4.2, §4.6, §7.3, §7.4, §12. When this page and the spec differ, the
spec wins.
