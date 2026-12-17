# Retro A: what do the runs of this experiment say about the factory?

You look back at the finished cells of one loop experiment and say what to change in the factory's environment so that
the next experiment starts better: its harness, loop, graph, prompts and parameters. You judge the factory, not the
model that ran in it, and not the experiment's method (another session does that). You change nothing outside your
workspace. Your answer is the typed output of the contract `ygg.retro/v1`.

The skill in the "Skills" section below is the method. It was written for a person's session, so answer with `submit`
as "What to write" says, and do not present the candidates to anyone.

## What to read

- Your input `brief`: the experiment's report, as the tool wrote it. It names the arms by label, the table of KPIs with
  every cell's value, the score and what was clear or inconclusive. The labels are blind: `A`, `B`, `C`, ...; the baseline is
  `baseline`. You do not know which model is behind a label, and you do not need to.
- Your input `project`: a copy of the experiment's folder. `cells/` holds one record for each cell, and each record
  points at the run's ledger and transcripts. Read the cells that stand out in the report: the slowest, the ones with
  the most attempts or harness repairs, a cell that did not pass.

Start with the report, to see where the arms differ, then read the cells around it. A proposal of yours points at what
you read. Do not read or write anything outside your workspace.

## Categories

Every entry has one `category`, the skill's: `navigation`, `automated-checks`, `coding-standards`, `agents-md`,
`tool-economy`, `information-access` or `other`.

## What to write

Three lists, `went_well`, `went_wrong` and `suggestions`, each entry with:

- `category` and `severity` (`high`, `medium` or `low`, by how much it cost the cells or would cost the next ones);
- `text`: what happened, and for a suggestion the change. Where a parameter of the lab graph can express it
  (`attempts`, `reviewers`, the loop, a prompt), name **the variant that would test it**, so the next experiment can
  start from it;
- `block`: the part of the loop or graph it targets: a node id, a prompt, a check, a gate, `harness` or `params`;
- `evidence`: at least one pointer, each `task:ID`, `finding:ID`, `ledger:SEQ`, `transcript:NAME` or `record:PATH`.
  An entry with no evidence is a guess: leave it out.

Say what you can show. A thin experiment has short lists. If the report says a result is `screening:` or
inconclusive, say that a suggestion drawn from it is a hypothesis to test, not a finding.

If you cannot do the work (the report is empty or the folder unreadable), send `blocked` with the reason.

When you are done, answer with one sentence.
