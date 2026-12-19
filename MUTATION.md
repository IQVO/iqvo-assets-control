# Mutation testing

> gremlins v0.6.0, settings in `.gremlins.yaml` (workers 1, timeout-coefficient 30, thresholds `efficacy: 97`,
> `mutant-coverage: 97`, plain numbers so the gate is live). Fleet rule: `.claude/rules/fleet/property-and-fuzz-testing.md` section 4.

## What runs where

| Where | Command | Packages |
|---|---|---|
| `mutation-fast` CI job, every PR/push (blocking, timeout 30 min, `ulimit -v 4000000`) | `make mutation` | `MUTATION_FAST_PKGS` = `./internal/domain/landscape ./internal/domain/snapshot`, one `gremlins unleash` per package, the first one below the gate fails the job |
| `mutation` CI job, weekly schedule / dispatch | `gremlins unleash ./internal/domain --workers 1 --timeout-coefficient 30` (= `make mutation-full`) | the whole domain layer as one run |

Before this change `mutation-fast` mutated `internal/domain/landscape` only. It now loops over every class-A
package (PBT.md "Model-based coverage": `internal/domain/snapshot` is the only stateful aggregate) plus landscape,
which was already gated. The Makefile variable is the single list; CI runs `make mutation`.

## Measurements (per package, `go clean -testcache` first, private GOCACHE, 2026-12-19)

| Package | Class | Before (origin/develop) | After (this branch) | In the PR loop |
|---|---|---|---|---|
| `internal/domain/snapshot` | A | 14 killed, 0 lived, 0 not covered: efficacy 100.00%, coverage 100.00% | 14 killed, 0 lived, 0 not covered: 100.00% / 100.00% | yes (new) |
| `internal/domain/landscape` | B | 125 killed, 0 lived, 0 not covered: 100.00% / 100.00% | 125 killed: 100.00% / 100.00% | yes (unchanged) |
| `internal/domain/bundle` | B | 15 killed, 1 lived: efficacy 93.75%, coverage 100.00% (below 97) | 16 killed, 0 lived: 100.00% / 100.00% | no (class B; the weekly run covers it) |
| `internal/domain/finding` | B | 46 killed, 3 lived, 3 not covered: efficacy 93.88%, coverage 94.23% (below 97) | unchanged | no (see below) |

The snapshot package was already at 100% from its example tests and wave 1's lifecycle property; the new model
test keeps it there with a stronger oracle (every getter after every command, illegal commands, exact clock
boundaries, Restore round-trip), proven by the hand mutations listed in PBT.md.

`internal/domain/fleet` (served read model, 363 mutants, 100% when last measured in `.gremlins.yaml`) and the
application layer are not class A and stay in the weekly run only.

### Survivors

- `bundle.go:61` CONDITIONALS_BOUNDARY (`total > MaxTotal`): LIVED before; killed by the new
  `TestNewTotalSizeBoundary` (exactly `MaxTotal` bytes accepted, one more refused).
- `finding.go:88:28` and `finding.go:91:18` CONDITIONALS_BOUNDARY (`<` -> `<=` in the sort less-function): each sits
  behind an `a != b` guard on the same key, so equality never reaches the comparison: equivalent mutants.
- `finding.go:93:38` CONDITIONALS_BOUNDARY (`a.SubjectID+a.ApplicationID < ...`): killable only by two findings of the
  same rule and code whose concatenated subject+application strings are equal but split differently; not written in
  this PR (finding is class B and outside the PR loop). Left for the weekly run.
- `finding.go:222` (3 NOT COVERED): conditions inside a tagless `switch { case ...: }`, the coverage-profile
  artefact described in HARNESS.md (cover does not instrument `case` expressions).

The weekly `mutation` job measures `./internal/domain` as one run (98.82% / 99.42% when last measured), so these
survivors do not fail it.
