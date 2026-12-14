# Contributing to scampi

Hi, and thanks for considering a contribution to scampi!

scampi is a small, solo-developed project. PRs and issues are very
welcome, but a few notes will save us both some friction.

## Finding something to work on

Two labels are the front door:

- [**`good first issue`**](https://github.com/scampi-dev/scampi/issues?q=is%3Aopen+label%3A%22good+first+issue%22):
  small, self-contained, and reviewable without knowing the whole
  architecture. Pick one of these first even if you're an experienced
  Go dev; it's the cheapest way to meet the test gates and the lint
  rules once, on something small.
- [**`help wanted`**](https://github.com/scampi-dev/scampi/issues?q=is%3Aopen+label%3A%22help+wanted%22):
  bigger, and genuinely better with outside eyes. Coverage gaps,
  portability questions, anything where "it works on my machine" is
  the whole problem.

Neither label is a difficulty rating, and neither is a judgment about
you. They exist because GitHub's own newcomer views key on these two
names, so an issue without one is effectively invisible to anyone
arriving at the repo cold, however tractable it is. An issue earns
`good first issue` when it is confined to one file or one tight
cluster, the issue text already names the file and the expected
outcome, a test or some visible output can prove it's done, and
nothing about the *what* is still open. It earns `help wanted` when
the scope is clear but finishing it well takes hours, hardware or
domain knowledge the owner hasn't got: coverage sweeps, platform
semantics, anything where the honest answer is "works on my machine."

Everything else is deliberately unlabeled rather than labeled "hard."
If an issue looks interesting and carries neither label, take it
anyway and say so in the thread.

**Comment on the issue before you start**, and it gets assigned to you.
That's not bureaucracy, it's the only way anyone can see what's in
flight: the assignee list is the register, and an unassigned issue
reads as unclaimed no matter how long you've been working on it.

### The labels

Every open issue carries a `kind`, a `priority` and an `impact`. Read
them as the owner's ordering, not as promises.

| Label                  | Means                                                                               |
| ---------------------- | ----------------------------------------------------------------------------------- |
| `kind/*`               | what the change is: bug, feature, enhancement, optimization, testing, documentation |
| `priority/*`           | when it gets looked at: critical, high, medium, low                                 |
| `impact/*`             | how many users feel it: high, medium, low                                           |
| `compat/breaking`      | changes behavior userland depends on. Fine pre-1.0, but say so in the PR            |
| `status/*`             | why it's stalled: blocked, need more info, parked, abandoned                        |
| `reviewed/*`           | triage outcome: confirmed, duplicate, invalid, won't fix                            |
| `agent/ready`          | self-contained, with a reproducer and acceptance criteria                           |
| `agent/needs-decision` | waiting on a design call from the owner                                             |

The two `agent/*` labels need a word of explanation, because they
affect you directly.

`agent/ready` means the issue was written to be picked up without
further conversation: it states what's wrong, where, and what "fixed"
looks like. That makes it good for a human contributor too. **But the
owner also runs a coding agent over that queue unsupervised**, so an
unassigned `agent/ready` issue can grow a PR overnight. Claim it and
it comes off the queue. This is the one label where not commenting
first can cost you an evening.

`agent/needs-decision` means it's blocked on a product or design call,
not on effort. The options are usually written up in the issue
already. Don't start coding one of these; add your view to the thread
instead, which is often what unblocks it.

## Filing issues

Pick an issue template that matches what you're filing:

- **Bug**: something is broken or behaves wrong
- **Feature**: you want scampi to do something it currently doesn't

If neither fits (a question, a vague idea, a "should we?"), file a
plain issue and we'll figure out the right shape together.

For **security issues**, please don't file a public issue.
[`SECURITY.md`](./SECURITY.md) has the disclosure path.

## Pull requests

A PR template will pre-fill a few sections (summary, linked issue,
test plan, checklist). Fill them in honestly; "test plan: not sure how
to test this" is a fine answer that opens a conversation.

A few load-bearing expectations:

- **Link an issue.** New PRs without an issue tend to stall while
  we figure out whether the change is wanted. Open the issue first if
  there isn't one.
- **One concern per PR.** Combined "fix bug + refactor module + tweak
  unrelated lint" PRs are hard to review and harder to revert.
- **Tests when reasonable.** Behavior changes usually want an
  integration test under `test/`. Pure-function tweaks usually want a
  small unit test next to them. "I didn't add tests because X" is also
  a reasonable answer if X is honest.

## Building and testing

You'll need Go (the version in `go.mod` or newer) and [`just`](https://github.com/casey/just)
on your `PATH`. The repo is a single Go module, so `go build ./...`
works, but `just` recipes do the right thing without you having to
remember flags.

```bash
just build       # build the scampi binary to ./build/bin/
just test fast   # fast tests, no containers, no race detector
just lint        # golangci-lint + codebase invariant rules
just fmt         # format Go + markdown tables
```

Two test tiers:

```bash
just test fast   # per-commit gate, run before every commit (with just lint)
just test full   # complete run: race + containers + testkit + bench smoke
```

CI runs `full`. Hitting `fast` locally before every commit catches
regressions where the feedback loop is tight rather than waiting for CI
to fail.

`just test` (bare) shows the full list of test recipes.

## Code style

The mechanical bits are enforced by `just lint`, which is the source
of truth, so there are no rules to memorize. A couple of conventions the
linter doesn't catch:

- **Comments earn their place** by explaining *why*, not *what*.
  Don't restate what the code already says.
- **Section banners look like this:**
  ```go
  // Title
  // -----------------------------------------------------------------------------
  ```
- **Naming**: the project's terminology is StepKind, Step, Op,
  Target; the linker emits `Declared*` types (`DeclaredConfig`,
  `DeclaredStep`, ...), the engine runs the bare execution nouns.
  Avoid `Impl`, `Handler`, `Spec`, and `Instance`/`Type` suffixes.
- **Test names** are `Test_Subject_Expectation`, where the expectation
  states the asserted outcome with a verb: `Test_SSH_RejectsWrongKey`,
  not `Test_SSH_ConnectWrongKey`. `just lint` enforces the shape and
  the verb vocabulary.

If you're unsure whether a change fits the project style, file the
issue first and we'll talk it through before you write code.

## Commit messages

Short, title-only, no body. We use GitHub magic keywords in
parentheses at the end:

```
feat(std): @size attribute for human-readable byte amounts (closes #250)
fix(lang/format): emit attributes on type-decl fields (refs #244)
```

- `(closes #N)` for everything that resolves an issue
- `(fixes #N)` for bug fixes specifically (label `kind/bug`)
- `(refs #N)` if the commit relates to an issue but doesn't close it

`<type>` matches conventional commits (`feat`, `fix`, `docs`, `chore`,
`refactor`, `test`, `ci`). Scopes are package-shaped (`(std)`,
`(lang/format)`, `(engine)`).

No commit bodies, no signed-off-by.

## Adding a new step type

If you're adding a new step kind:

1. Create `internal/step/<kind>/<kind>.go` implementing the
   `spec.StepKind` interface.
2. Add a config struct. Exported fields map to stub params by their
   snake_case name. No struct tags.
3. Declare the stub in the matching `internal/std/**/*.scampi`. Param
   types, defaults, validation attributes and doc comments all live
   there, and that stub *is* the step's user-facing reference, so it's
   the part to get right. `just lint` fails when the stub and the Go
   config drift apart.
4. Register in `internal/engine/registry.go`.
5. Cover it with an E2E scenario under `test/testdata/e2e/` exercising
   the full plan -> check -> apply pipeline.

## A note on scope

scampi is opinionated. The feature surface is intentionally narrow:
"batteries included" steps over plugin sprawl, deterministic
fail-fast execution over best-effort orchestration, the project's own
language over YAML/HCL templating.

A well-written PR can still get a "not in scope" response. Examples
of what's likely to bounce:

- **Plugin / extension APIs.** New step kinds belong in the standard
  library, not behind a runtime extension point.
- **Alternative config formats** alongside scampi (YAML, HCL,
  templating layers). One language, one mental model.
- **Best-effort retry / recovery** that masks underlying failures.
  scampi prefers fail-fast with a clear diagnostic over silent
  partial success.
- **Direct ports** of step implementations from other tools without
  rethinking the model in scampi terms.

If you're unsure, **file the issue first.** A short discussion before
you spend time coding is the cheapest possible alignment.

## Thank you

File the issue, send the PR, ask the question. The worst that can
happen is "no, but here's why," and even that's useful information
for both of us.

---

For questions that don't fit issues, my email is on
[my GitHub profile](https://github.com/pskry).
