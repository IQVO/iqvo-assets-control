# Mutation testing

> gremlins v0.6.0, settings in `.gremlins.yaml` (workers 1, timeout-coefficient 30, thresholds `efficacy: 97`,
> `mutant-coverage: 97`, plain numbers so the gate is live). Fleet rule: `.claude/rules/fleet/property-and-fuzz-testing.md` section 4.

## What runs where

| Where | Command | Packages |
|---|---|---|
| `mutation-fast` CI check, every PR/push (blocking): a matrix, one `mutation-fast-shard` leg per package or file group in parallel (fail-fast off, `ulimit -v 4000000`, timeout 30 min), the `mutation-fast` job green only when every leg is | `make mutation-pkg PKG=<pkg> [GROUP=<n>]` per leg (`make mutation` loops the same legs locally) | `MUTATION_FAST_PKGS` = `./internal/domain/landscape ./internal/domain/snapshot ./internal/domain/fleet`, fleet split into the 3 file groups of `.gremlins-groups.json`; the `mutation-fast-plan` job checks the split and reads the legs (`make -s print-mutation-legs`) so they follow the Makefile; each package or group below the gate fails its own leg |
| `mutation` job (scheduled.yml), weekly schedule / dispatch (timeout 90 min, `ulimit -v 4000000`) | `gremlins unleash ./internal/domain --workers 1 --timeout-coefficient 30` (= `make mutation-full`) | the whole domain layer as one run |
| `drift` job (scheduled.yml), weekly, advisory (timeout 90 min, `ulimit -v 4000000`) | the same full run, read by `scripts/coverage-quality.py` | the whole domain layer |

`internal/domain/fleet` joined the PR loop once it passed the per-package gate (below). It is most of the loop's
mutants (1094 of 1234): run serially the loop took about 43 minutes on a GitHub runner (develop run 50590117750:
landscape 55 s, snapshot 6 s, fleet 41 min 35 s), and as one parallel leg per package (#107) fleet alone still took
about 42 minutes. The drift job runs the same full gremlins pass as the weekly `mutation` job, so it
has the same budget and memory cap (it had 30 minutes and no cap, and took 35-38 minutes on this branch).

### Fleet file groups (the `mutation-fast` critical path)

gremlins v0.6.0 mutates one package per call, so fleet now runs as the 3 file groups of `.gremlins-groups.json`, one
`mutation-fast-shard (./internal/domain/fleet <n>/3)` leg each. `make mutation-pkg PKG=./internal/domain/fleet
GROUP=<n>` passes `--exclude-files` a regex of the OTHER groups' files (gremlins matches it against paths relative to
the package dir: `-E '^systems\.go$'` drops that file's 11 mutants, `-E 'internal/domain/fleet/systems\.go$'` drops
none). Each group is gated ON ITS OWN by the unchanged `.gremlins.yaml` thresholds (97/97), which is stricter than
one fleet-wide score: a weak group can no longer hide behind a strong one. The thresholds were not touched.

- Completeness: every non-test `.go` file of fleet sits in exactly one group. `scripts/test_mutation_groups.py`
  (guide-lint job, `make harness-test`) asserts it on the real tree, and the `mutation-fast-plan` job runs the same
  check before it emits the legs. A file in no group therefore fails CI; even before that, a run excludes only the
  other groups' files, so an unlisted file would be mutated by every group, never by none.
- Disjoint and whole: `make mutation-groups-check` runs gremlins dry runs of the package and of each group and
  requires the groups' mutant sets to be disjoint with the package's as their union: `1094 mutants = 401 + 322 + 371`
  (1091 runnable + 3 not covered; 44 source files, `interfaces.go` has no mutants).
- Balance: by the seconds each file's mutants took in CI, not by count. A first split balanced by count (363/364/364
  runnable) gave legs of 14 min 13 s, 15 min 06 s and 18 min 13 s (run 50690697854), because the 4 loop mutants that
  time out cost 2-3 minutes each (`flows.go:114` 177 s, `graph_build.go:146` 167 s, `impact.go:117` 115 s twice) and
  2 of them sat in one group. The checked-in split is `suggest --by-time` over those legs' logs: about 924 s of
  mutants per group. To rebalance (new files, new slow mutants), concatenate the fleet legs' job logs and run
  `python3 scripts/mutation_groups.py suggest --by-time ./internal/domain/fleet 3 < legs.log`.
- Timeout 30 minutes per leg (a group needs about 16), `ulimit -v 4000000` as before.

| Fleet group | Files | Mutants (runnable + not covered) | Local (gate 97/97) | CI leg (job time) |
|---|---|---|---|---|
| 1/3 | 14 | 401 + 0 | 386 killed, 2 lived, 13 timed out: 99.48% / 100.00% | 395 killed, 4 lived, 2 timed out: 99.00% / 100.00%, 14 min 54 s |
| 2/3 | 15 | 322 + 0 | 297 killed, 3 lived, 22 timed out: 99.00% / 100.00% | 318 killed, 3 lived, 1 timed out: 99.07% / 100.00%, 13 min 35 s |
| 3/3 | 15 | 368 + 3 | 348 killed, 6 lived, 3 not covered, 14 timed out: 98.31% / 99.16% | 362 killed, 5 lived, 3 not covered, 1 timed out: 98.64% / 99.19%, 19 min 32 s |

Local = the three groups side by side on a frozen copy (`gremlins unleash ./internal/domain/fleet --exclude-files
...`, exit 0 each, about 22 minutes) on a laptop at load 40-110, which turned dozens of slow mutants into TIMED OUT;
CI = run 50693278743 on this branch (each leg exit 0, `mutation-fast` and `ci-gate` green). Every survivor in either
run is one of the equivalent mutants below; a few of them (`briefing_groups.go:137`, `paths.go:262`,
`decisions_markdown.go:77`/`:81`) are KILLED or TIMED OUT in some runs, so the LIVED count per group moves by one or
two. The slowest leg also moves with the runner: group 3 ran on a slower machine (coverage pass 6.3 s against 4.1 s,
each of its files about 23% slower than in the run the split was balanced on), so the check took 20 minutes from
plan to verdict this time and 18.6 with the count-balanced split; on runners of equal speed each group is about
15.5 minutes of mutants.

`make mutation` runs these legs one after another (landscape, snapshot, fleet 1/3, 2/3, 3/3); `make mutation-pkg
PKG=./internal/domain/fleet` without `GROUP` still mutates the whole package in one run, as before the split.
The weekly `mutation` job (scheduled.yml, `make mutation-full`) is unchanged: one run over `./internal/domain`.

## Measurements

Before: the weekly `mutation` run on develop (run 50549950198, 2026-12-19, develop at d64eb40), which failed the gate
as a whole: efficacy 92.31%, mutator coverage 95.44% (1044 killed, 87 lived, 54 not covered, 4 timed out). After:
this branch merged with develop (which has since added the decision records of ADR 0016 to fleet and landscape),
`go clean -testcache` first, private GOCACHE: the whole run scores efficacy 98.84%, mutator coverage 99.77%
(1281 killed, 15 lived, 3 not covered, 4 timed out), locally (`make mutation-full`, 51 min) and in the weekly workflow
dispatched on this branch (run 50571123265, 40 min). `make mutation` gives the per-package rows below.

| Package | Class | Before (weekly run on develop) | After (this branch) | In the PR loop |
|---|---|---|---|---|
| `internal/domain/fleet` | B/C (+D) | 843 killed, 84 lived, 51 not covered: efficacy 90.94%, coverage 94.79% | 1074 killed, 13 lived, 3 not covered, 4 timed out: 98.80% / 99.72% | yes (new) |
| `internal/domain/finding` | B | 46 killed, 3 lived, 3 not covered: 93.88% / 94.23% | 51 killed, 2 lived, 0 not covered: 96.23% / 100.00% | no (class B; its 2 survivors are equivalent) |
| `internal/domain/landscape` | B | 125 killed: 100.00% / 100.00% | 126 killed: 100.00% / 100.00% | yes (unchanged) |
| `internal/domain/snapshot` | A | 14 killed: 100.00% / 100.00% | 14 killed: 100.00% / 100.00% | yes (unchanged) |
| `internal/domain/bundle` | B | 16 killed: 100.00% / 100.00% | 16 killed: 100.00% / 100.00% | no (the weekly run covers it) |

`finding` stays out of the PR loop: on its own it is 51 killed against 2 equivalent survivors (96.23%), below the
97 gate only because the package is small; the weekly run, where it is measured with the rest, passes.

### How the survivors were killed

- Connection paths: `TestPathsBetweenMatchTheBruteForceReferenceProp` compares `PathsBetween` with a brute-force
  enumeration of simple paths over random fleets (cycles, mutual and self dependencies, every hop limit), and
  `TestChainsAreCappedAtThreeAcrossBothDirections` pins the three-path cap.
- Integration options: `TestRecommendationsFollowTheirRulesProp` restates every recommendation rule;
  `TestEveryIntegrationGolden` pins the recommendations and summary of every provider and consumer pair.
- Briefings: `TestEveryBriefingGolden` pins the briefing of every resource of the fixture; `briefing_edges_test.go`
  adds the edges the fixture lacks (a flow of no journey, an owner of more than three systems, a subdomain's
  members, a message without owners).
- Containers, target resolution, builder rules and decision records: example tests per rule
  (`containers_edges_test.go`, `explore_resolve_test.go`, `builder_rules_test.go`, `decisions_markdown_test.go`,
  landscape `decision_path_test.go`).
- `finding.go` sort: `TestFindingsOfEqualSortKeysKeepTheirRuleOrder` (two findings whose subject and application
  join to the same string keep their rule order).
- Tagless switches: `go tool cover` does not instrument the case expressions of a `switch { case ...: }`, so every
  mutant in them was NOT COVERED (32 of the 54; HARNESS.md pitfall). They are ifs now, same behaviour, and their
  mutants are measured and killed: `writeSignal` (agent_findings.go), `readObjects` (containers_k8s.go),
  `handoffStatus` and `stepProofs` (journeys.go), `journeyRows` (resources.go), `MediaType` and `integrity`
  (specifications.go), `unresolvedProblem` (finding.go).

### Equivalent mutants (the 15 that live)

| Where | Mutator | Why no test can kill it |
|---|---|---|
| `finding/finding.go:88:28`, `:91:18` | CONDITIONALS_BOUNDARY `<` -> `<=` | the comparison sits behind an `a != b` guard on the same key, so it never sees equal values |
| `fleet/paths.go:249:89` | ARITHMETIC_BASE, INVERT_NEGATIVES (`len(ids)-1`) | only the capacity of `make([]PathHop, 0, len(ids)-1)` changes; `path` is always called with 2 or more ids |
| `fleet/paths.go:262:70` | CONDITIONALS_BOUNDARY `len(backward) > 0` -> `>= 0` | `prefer == HopDependedOnBy` only on a backward chain, whose every hop has the backward dependency |
| `fleet/paths.go:267:15` | CONDITIONALS_BOUNDARY `len(sums) > 0` -> `>= 0` | a hop joins adjacent systems, so one direction always has a dependency and `sums` is never empty |
| `fleet/paths.go:206:42` | CONDITIONALS_BOUNDARY `len(frontier) > 0` -> `>= 0` | `bfs` only goes on with an empty frontier, which adds nothing |
| `fleet/briefing_groups.go:137:17` | CONDITIONALS_BOUNDARY `down > 1` -> `>= 1` | `down == 1` is taken by the `if` before it |
| `fleet/agent_surfaces.go:213:22` | CONDITIONALS_BOUNDARY `AuthorityRank(v) > 0` -> `>= 0` | `AuthorityRank` answers -1 or 1..4, never 0 |
| `fleet/flows.go:71:18` | CONDITIONALS_BOUNDARY `len(d.facts) > 0` -> `>= 0` | stores an empty fact map for a flow; every read (`b.flowFacts[f][s]`) gives the zero fact either way |
| `fleet/specifications_parse.go:53:18` | CONDITIONALS_BOUNDARY `childIndent < 0` -> `<= 0` | `childIndent` is -1 or the indent of an indented line (indent 0 is handled above), never 0 |
| `fleet/specifications_parse.go:67:40` | CONDITIONALS_BOUNDARY `i >= 0` -> `> 0` | the value is trimmed first, so `" #"` never starts it |
| `fleet/decisions_markdown.go:74:12`, `:77:12`, `:81:11` | CONDITIONALS_BOUNDARY on `start` | `start` is -1 or a line index plus one, never 0 |

Not covered (3): `fleet/explore.go:31:63` (ARITHMETIC_BASE in a package-level `var` initializer) and
`fleet/graph.go:33:26` (ARITHMETIC_BASE, INVERT_NEGATIVES of the constant `DetailContainers = -2`): the cover tool
instruments statements inside functions only. Timed out (4, counted neither killed nor lived): `fleet/flows.go:114`,
`fleet/graph_build.go:146`, `fleet/impact.go:117` (twice), loop mutants that never end.
