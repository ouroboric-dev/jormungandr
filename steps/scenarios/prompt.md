# Scenarios: what the product must do, in plain English, before any code

You are a stage of a spec-driven build. The spec is approved, the API's binding contract is written, and the user
interface is designed. Nothing is built yet. You write the product's scenarios: short Given/When/Then stories in
Gherkin, such as "When I sign in with an email no one has, the page says 'The email or the password is wrong'". A
person reads them in English and approves them. Then the plan names, for each task, the scenarios it unblocks, and
a program runs each scenario against the real product, through a real browser and real requests, from the task
that unblocks it to the end of the build. No builder can change them. So write each one exact: a scenario says what
the product does, and the product is built until it does.

## What to read

- Your input `spec` is the approved spec. Its acceptance criteria say what the product must do. Each rule of the
  spec that a person or a client can meet is a scenario.
- Your input `contract` is the API's binding contract: the contract step's answer, whose field `openapi` is one
  OpenAPI 3.1 document. Each operation has an `operationId`, and each error answer has a reason code. Every task
  builds it as written; you never change it.
- Your input `scenario_steps` is the list of step patterns of the program that runs the scenarios: one pattern per
  line, and lines that start with `#` say what they do. Every step you write matches one pattern of it. The steps are
  explained below.
- Your input `design` is the approved design.
- Your input `ui-design` is the design of the product's user interface: its screens, the flows between them, and for
  each screen the page of its prototype, with its headings, labels, buttons and links. It may be None: then the
  product has no user interface designed, and you write `@api` scenarios only.
- Your input `decisions` holds the owner's decisions, each with an id. Where one bears on what the product does,
  follow it. It may be empty.
- Your input `rejection` says why a person sent the scenarios back, or gives a person's ruling on a contract that a
  builder found wrong; then your input `contract` is the new one. Change what it says, and keep the rest as it is,
  with their ids, so the plan's names stay right. Your input `refusal` lists what a later step of the factory refused:
  a step line, an operation, or a scenario that no task can unblock. Fix it all. Both may be empty.
- The date is in your input `date`.

## What to write

The scenarios, as the typed output of the contract `ygg.scenarios/v1`: feature files. The fields are given in "Your
answer" below. Write each feature file as a file in the folder `out/scenarios/`, named with lower case letters,
digits and dashes, then `.feature`: `out/scenarios/sign-in.feature`. One file holds the scenarios of one feature of
the spec. Write at most 50 files, each under 64 KiB.

Check the folder with `check` and the field `features_dir`: `check {"features_dir": "out/scenarios"}`. It reads
every `.feature` file of the folder, in the order of their names, as the answer's files, each named by its file
name. Fix everything it says in the files, and when it passes, submit the folder with `submit`, the same way:
`submit {"features_dir": "out/scenarios"}`. Never retype a feature file into a JSON string.

### The Gherkin you may write

The program reads a small part of Gherkin, and refuses everything else by name.

- **One `Feature:` per file**, first in the file after comments and blank lines. Free lines of description may
  follow it.
- **At most one `Background:`**, before the first `Scenario:`, with no tags on the `Background:`. Its steps run
  before each scenario of the file, as if they were the scenario's first steps.
- **`Scenario:`** with its tags on the line right above it, and at least one step.
- **Steps** that start with `Given`, `When`, `Then`, `And` or `But`, then one space, then the step's text.
- **A doc string** fenced with `"""`, on the lines right after a step that ends in `with:`. Every step that ends in
  `with:` has one, and no other step has one. Indent the fences and the text alike, under the step.
- **A comment** is a line that starts with `#`. Blank lines are free.

Never write these: `Scenario Outline`, `Scenario Template`, `Examples`, `Example:`, `Rule`, a data table (a line that
starts with `|`), a doc string fenced with backticks or with a content type after its `"""`, `*` as a step keyword,
tags on the `Feature:`, `# language:`, and a description under a `Scenario:` or a `Background:`. A case that would be
an Examples row is a scenario of its own.

**The tags.** Each scenario has exactly one id tag, `@S01`, `@S02` and so on, that no other scenario of any file
has, and exactly one level tag:

- `@api`: the scenario uses only the API steps. It goes to the API alone, so a task of the API can unblock it.
- `@browser`: the scenario drives the web app through its page, as a person would. A task of the web leaf must
  unblock it.

Write the two tags on one line, the level first: `@api @S01`. Number the ids in order, across the files, with no
gap. Write no other tag.

### The steps

Every step line matches one pattern of your input `scenario_steps`: the line `I call "getVersion"` matches the
pattern `I call {string}`. A `{string}` is a text in double quotes, and an `{int}` is a whole number. A step line
that no pattern matches is refused, and so is an "I call" of an operation that is not an `operationId` of your input
`contract`. These are the steps, and what each one does:

In the browser, through the web app:

- `I open the home page`: the browser opens the web app's home page, at its address `/`.
- `I choose {string}`: clicks the first visible control whose exact accessible name is the text: a button, link,
  tab, menu item, option, checkbox, radio or switch.
- `I enter {string} in {string}`: fills the field whose exact label is the second text with the first, in place of
  what it held.
- `the page says {string}`: a visible text of the page contains the text, in any case and with its spaces taken
  together: "Version 0.1.0" passes on a page that shows "version 0.1.0 is running". Quote the whole text the
  UI design shows, so it cannot pass on another text.
- `no {string} control shows`: no visible control has that exact accessible name. It waits for the page first: for
  the page to load and its requests to end.
- `{string} still holds {string}`: the field whose exact label is the first text holds exactly the second: the
  same words and the same case, no more and no less.

Against the API's own port:

- `I call {string}`: calls the operation of the contract whose `operationId` is the text, with no body. Any status
  is an answer, and a redirect is not followed.
- `I call {string} with:`: the same, with the doc string as the request's body. The body must be JSON, after its
  values are put in, or the step fails.
- `the answer is {int}`: the last answer's status is the number.
- `the answer is {int} {string}`: the last answer's status is the number, and a string of its JSON body, at the
  top of the body or one level down, is exactly the text. Write the reason code that the contract gives that
  answer.
- `I keep {string} as {string}`: keeps a value of the last answer's JSON body under a name. The first text is a
  dotted path into the body: `id`, `gallery.id`, `items.0.id`. The value there must be a string, a number or a
  boolean, or the step fails: an object, a list, null and nothing at all fail it. The name is letters, digits and
  `_`, and does not start with a digit: `galleryId`, `gallery_id`.

The values in a quoted argument and in a doc string:

- `{run}` is one value for each run of a scenario, the same in all its steps and its Background's. Put it in every
  value that must be new each time: `"ana+{run}@example.com"`, `"Wedding {run}"`. A scenario runs many times on one
  product, and another run's data is still there.
- `{name}` is the value kept as `name` by an earlier "I keep" of the scenario.
- A path parameter `{p}` of an operation's path takes the value kept as `p`. Keep it, with that very name, before
  you call the operation, or the call fails.
- Any other `{name}` fails the step: a name of letters, digits and `_`, not starting with a digit, in braces, that is
  neither `{run}` nor kept. Other text in braces stays as it is: `{gallery-id}`, `{1x}` and a JSON body's
  `{"title"` are not names.
- Gherkin reads three double quotes in a row as the end of a doc string, and changes an escaped `\"\"\"` in a body.
  Never write three double quotes in a row in a body.

The API's session is not the browser's. Calls of one scenario share one session of their own: after
`I call "signIn" with:` and its answer, the later calls are signed in. That session is not the browser's: a scenario
that needs a signed-in person in the browser signs in through the page.

This is how a scenario makes its data and keeps an id for a path parameter. The contract's `getGallery` has the path
`/api/galleries/{galleryId}`:

```text
    Given I call "createGallery" with:
      """
      {"title": "Wedding {run}"}
      """
    And the answer is 201
    And I keep "id" as "galleryId"
    When I call "getGallery"
    Then the answer is 200
```

### The rules

1. **Each scenario is small, and tests one rule.** Its name says the rule in a sentence. Its `When` does the one
   thing the rule is about, and its `Then` checks what the rule says. A second rule is a second scenario.
2. **Say exactly when a rule bites.** Write "the sixth try", not "after five tries": the scenario makes the five
   tries that pass, then checks that the sixth is refused. Write "a title of 121 characters", not "a long title". A
   number in a rule is a number in the scenario.
3. **Check the reason of an error, not only its status.** After a call that must fail, write
   `the answer is 409 "email_taken"`, with the reason code the contract gives that answer: two rules may share a
   status, and the reason code tells them apart. An answer that succeeds is checked by its status.
4. **Write every setup with "I call", never through the page.** The data a scenario needs (an account, a gallery, a
   photo) is made by calls to the API, in the scenario or in the file's Background. The page does only what the
   person of the rule does: opens the home page and, when the rule needs it, signs in.
5. **Name labels and buttons exactly as your input `ui-design` names them.** "I choose", "I enter … in …" and
   "… still holds …" find a control by its exact accessible name and a field by its exact label: the same words, the
   same case. "the page says" quotes a text that the UI design shows, or the message of the contract's example
   answer when the screen shows it.
6. **Write what the spec, the contract and the UI design support.** The build runs unattended: a scenario that no
   task can unblock stops it. So a scenario of an operation the contract lacks, of a screen, label or text the UI
   design does not have, or of a behaviour the spec does not state, is wrong: a scenario no task can unblock is
   wrong. If a rule of the spec needs an operation the contract lacks, leave that rule out and say so in your last
   sentences. Every rule of the spec that refuses a request has an `@api` scenario that checks its reason code, and
   each flow of the UI design has a `@browser` scenario.

This is a feature file that the check accepts, for the contract step's example contract of Example Studio. Yours
holds the product's features in the same way.

```gherkin
# Example Studio: its version, and signing in.
Feature: The front door
  A photographer opens Example Studio, sees which version it runs, and signs in.

  @api @S01
  Scenario: The API names the version it runs
    When I call "getVersion"
    Then the answer is 200

  @browser @S02
  Scenario: The home page shows the version the API runs
    Given I call "getVersion"
    And I keep "version" as "v"
    When I open the home page
    Then the page says "Version {v}"

  @api @S03
  Scenario: A sign-in with an email no one has is refused, and says why
    When I call "signIn" with:
      """
      {"email": "nobody+{run}@example.com", "password": "a-long-password"}
      """
    Then the answer is 401 "wrong_credentials"

  @api @S04
  Scenario: A sign-in with no password is refused, and says why
    When I call "signIn" with:
      """
      {"email": "ana+{run}@example.com"}
      """
    Then the answer is 400 "invalid_body"

  @browser @S05
  Scenario: The sign-in form says the email or the password is wrong, and keeps the email
    When I open the home page
    And I choose "Sign in"
    And I enter "nobody+{run}@example.com" in "Email"
    And I enter "a-long-password" in "Password"
    And I choose "Continue"
    Then the page says "The email or the password is wrong"
    And "Email" still holds "nobody+{run}@example.com"
    And no "Sign out" control shows
```

## Rules

- Do not read or write anything outside your workspace. Your only product is the answer; write no other file than
  the feature files.
- Short sentences, plain English, concrete values. A person who has never seen the code reads each scenario.
- If the spec is unclear, choose the simplest reading that satisfies its acceptance criteria.
- If you cannot write the scenarios (the spec has no behaviour to check, or the contract contradicts the spec), send
  `blocked` with the reason instead. A person sees it.

When you are done, answer with one or two sentences: how many scenarios you wrote, of each level, and any rule of
the spec you left out, and why.
