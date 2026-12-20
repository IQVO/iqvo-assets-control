# Property-based and fuzz tests

> Fleet rule: `.claude/rules/fleet/property-and-fuzz-testing.md`. Run: `make prop` (rapid, 1000 checks), `make fuzz-smoke` (every `Fuzz*`, 10s each).

## Fuzz targets (Go native fuzzing)

| Target | Package | Contract |
|---|---|---|
| `FuzzDecodeStrictAcceptsOnlyOneJSONValue` | `internal/adapters/inbound/a2a` | FuzzDecodeStrictAcceptsOnlyOneJSONValue: any bytes either decode or are rejected; an accepted document is one JSON value (trailing data, including a stray closing bracket, is never accepted), or empty (documented: an absent docume |
| `FuzzParseSkillRequest` | `internal/adapters/inbound/a2a` | FuzzParseSkillRequest: whatever text a caller sends as the first message part, the request is either a skill request with a skill id or a 400 request-shape problem, never a panic or another outcome. |
| `FuzzSkillArguments` | `internal/adapters/inbound/a2a` | FuzzSkillArguments: any skill id with any argument bytes, over the real reader of the fixture fleet, answers a result or a client-side problem (400 invalid argument, 404 not found, 409 not completed): never a panic and never a 500 |
| `FuzzParseURIs` | `internal/adapters/inbound/mcp` | FuzzParseURIs: any URI never panics; an accepted system URI round-trips (prefix + id, no slash, no control character), an accepted specification URI too, and the two shapes never overlap. |
| `FuzzValidKey` | `internal/adapters/inbound/mcp` | FuzzValidKey: an idempotency key is valid exactly when it is 1-128 printable ASCII characters (the REST Idempotency-Key rule), and the error is always an invalid-parameter tool error. |
| `FuzzOptionalIDAndCode` | `internal/adapters/inbound/mcp` | FuzzOptionalIDAndCode: bounded, control-free ids and UPPER_SNAKE finding codes are the only ones accepted. |
| `FuzzToolArguments` | `internal/adapters/inbound/mcp` | FuzzToolArguments: any tool of the server called with any argument bytes answers a result or an isError tool result or a protocol error (never a panic, never a hang) and no isError text is the internal-error slug: a bad argument i |
| `FuzzResourceURIs` | `internal/adapters/inbound/mcp` | FuzzResourceURIs: any URI read from the server answers a resource or a protocol error, never a panic. |
| `FuzzRESTRequests` | `internal/adapters/inbound/http` | FuzzRESTRequests: any operation of the contract with any path parameter, query string, Accept and Idempotency-Key header and body answers below 500 (a handler panic is recovered into a 500, so it shows here too), and a client erro |
| `FuzzIdempotencyKeyHeader` | `internal/adapters/inbound/http` | FuzzIdempotencyKeyHeader: a header value is a valid key exactly when it is at most 128 printable ASCII characters (empty = no key); anything else is refused, never truncated or altered. |
| `FuzzNegotiate` | `internal/adapters/inbound/http` | FuzzNegotiate: any Accept header never panics; the chosen representation is always one of the offers, and a header that names none of them (or rates them 0) is refused. |
| `FuzzPageListCursor` | `internal/application/usecases` | FuzzPageListCursor: any cursor string either pages the collection or is refused with an invalid-parameter error naming the cursor (never a panic, never another error); an accepted page respects the limit. |
| `FuzzNewInitiator` | `internal/domain/snapshot` | FuzzNewInitiator: any name and channel never panic; an accepted initiator is trimmed, at most 128 bytes per part, free of control characters, and validating it again returns it unchanged. |
| `FuzzRequestBy` | `internal/domain/snapshot` | FuzzRequestBy: any id, key and initiator never panic; a pending snapshot carries them verbatim. |
| `FuzzBundleNew` | `internal/domain/bundle` | FuzzBundleNew: any application, version and file never panic; an accepted bundle really satisfies the pushed-bundle invariants (kebab-case application, plain SemVer, clean relative UTF-8 paths, both descriptors) and a refusal is a |
| `FuzzTypeParts` | `internal/domain/landscape` | FuzzTypeParts: any string never panics; an accepted type has the documented shape and its parts are in it. |
| `FuzzVersions` | `internal/domain/landscape` | FuzzVersions: any two strings never panic; comparing is antisymmetric and a version equals itself. |
| `FuzzParseTarget` | `internal/domain/fleet` | FuzzParseTarget: any string never panics; an accepted target has a non-empty type without a colon and a non-empty id, and joins back to the input. |
| `FuzzParseSums` | `internal/domain/fleet` | FuzzParseSums: any bytes never panic; a nil file is "no file"; every kept entry maps a clean path to a lowercase digest (the digest is not validated as hex: a non-hex field of 64 bytes is kept, and ToLower may lengthen invalid UTF |
| `FuzzDocumentHeader` | `internal/domain/fleet` | FuzzDocumentHeader: any YAML-ish bytes never panic and yield values without surrounding quotes (a quoted value keeps its inner spaces). |

## Properties (pgregory.net/rapid)

| Test | Package | Property |
|---|---|---|
| `TestImportServiceModelProp` (+ `...Coverage`) | `internal/application/usecases` | Model-based test of the import service over the in-memory adapters (replaces wave 1's `TestImportQueueProp`): REST and MCP requests with and without keys, scheduled imports, worker runs and crashes, stale sweeps, outages, clock moves and bundle pushes agree with an independent model (see "Model-based coverage"). |
| `TestDiffOfPredictsTheEditProp` | `internal/domain/fleet` | Removing, renaming and adding items of every collection in any order gives exactly those ids as removed/changed/added; relationships and findings dropped/added come back as removed/resolved and added/opened; diffing backwards swaps added and removed; a model diffed with itself is empty. |
| `TestPageListWalkReassemblesTheCollectionProp` | `internal/application/usecases` | TestPageListWalkReassemblesTheCollectionProp: walking a collection page by page with any limit yields every item exactly once, in order, each page at most limit long, the cursor empty exactly on the last page. |
| `TestPageListCursorSurvivesInsertionsProp` | `internal/application/usecases` | TestPageListCursorSurvivesInsertionsProp: a cursor resumes after the item it names, wherever that item now sits, so items added in front of it never repeat or skip an item. |
| `TestNewPageRequestProp` | `internal/application/usecases` | TestNewPageRequestProp: a limit is valid exactly in 0..500, a cursor in at most 1024 bytes, a cursor without a limit gets the default, and the request is paged exactly when it asks for a limit or a cursor. |
| `TestSnapshotModelProp` (+ `...Coverage`) | `internal/domain/snapshot` | Model-based test of the Snapshot aggregate (replaces wave 1's `TestSnapshotLifecycleProp`): every command legal and illegal, clocks at every boundary, compared with an independent model (see "Model-based coverage"). |
| `TestRequestRejectsBlankIDProp` | `internal/domain/snapshot` | TestRequestRejectsBlankIDProp: only an id with a non-space character opens a snapshot; the id is kept verbatim and the request time is stored in UTC. |
| `TestNewInitiatorProp` | `internal/domain/snapshot` | TestNewInitiatorProp: an initiator is accepted exactly when its trimmed name is empty (the unattributed zero value) or both parts are at most 128 bytes without a control character; an accepted one is trimmed and re-validating it c |
| `TestEvaluateProp` | `internal/domain/finding` | TestEvaluateProp: for any landscape the findings are well formed (stable fnd- id, the rule's severity, evidence never nil), unique by id, sorted by severity, code and subject, unchanged by evaluating twice or by the order the land |
| `TestMissingBundleAndSiblingCallRulesProp` | `internal/domain/finding` | TestMissingBundleAndSiblingCallRulesProp: two rules checked against a restatement of their definition: MISSING_BUNDLE is one finding per application that is not at bundle level, and FORBIDDEN_SIBLING_CALL one per non-event relatio |
| `TestNewAcceptsEveryValidBundleProp` | `internal/domain/bundle` | TestNewAcceptsEveryValidBundleProp: a kebab-case application, a plain SemVer and clean relative UTF-8 files holding the two descriptors always make a bundle whose digest is the files' digest, stamped in UTC. |
| `TestNewRejectsEachBrokenRuleProp` | `internal/domain/bundle` | TestNewRejectsEachBrokenRuleProp: from a valid bundle, breaking exactly one rule is refused with ErrInvalid. |
| `TestDigestIdentifiesTheFileSetProp` | `internal/domain/bundle` | TestDigestIdentifiesTheFileSetProp: the digest ignores insertion order but changes with any file's content, any file's name and the set of files (names without a newline: see PBT.md, observation O1). |
| `TestNewFileCountBoundaryProp` | `internal/domain/bundle` | TestNewFileCountBoundaryProp: a bundle holds 1 to MaxFiles files: exactly MaxFiles is accepted, one more is not. |
| `TestCompareVersionsIsAnOrderProp` | `internal/domain/landscape` | TestCompareVersionsIsAnOrderProp: CompareVersions agrees with SemVer precedence, is reflexive, antisymmetric and transitive, ignores a leading v, and every drawn version is a version. |
| `TestIsVersionRejectsMalformedProp` | `internal/domain/landscape` | TestIsVersionRejectsMalformedProp: dropping or garbling a part of a valid version makes it not a version. |
| `TestTypePartsRoundTripProp` | `internal/domain/landscape` | TestTypePartsRoundTripProp: a CloudEvents type built from its parts splits back into them, with or without the breaking-version suffix. |
| `TestClassificationProp` | `internal/domain/landscape` | TestClassificationProp: the result is one of Core, Supporting, Generic or empty, it is the first recognised part of a compound value, ignores case and spaces, and normalising twice changes nothing. |
| `TestImpactOfASystemIsTheReverseDependencyWalkProp` | `internal/domain/fleet` | TestImpactOfASystemIsTheReverseDependencyWalkProp: for any dependency graph, the systems affected by a system are exactly those that reach it by dependsOn edges within the depth, each at its shortest distance; a deeper walk keeps  |
| `TestImpactOfAnyTargetProp` | `internal/domain/fleet` | TestImpactOfAnyTargetProp: whatever the target (a system, service, event, command, query or channel of the fixture, in a model with random dependencies), the walk answers or refuses with a documented error, never lists the target' |
| `TestGraphProjectionIsConsistentProp` | `internal/domain/fleet` | TestGraphProjectionIsConsistentProp: any lens, detail, filter and focus gives a graph whose nodes are unique, whose edges join two of its nodes (no loops, unique ids, weight = merged relationships) and whose parents are drawn; a b |
| `TestParseTargetRoundTripProp` | `internal/domain/fleet` | TestParseTargetRoundTripProp: <type>:<id> parses back to its parts (the id may hold colons); a string with an empty part is not a target. |
| `TestPathsBetweenMatchTheBruteForceReferenceProp` | `internal/domain/fleet` | TestPathsBetweenMatchTheBruteForceReferenceProp: for random fleets (cycles, mutual and self dependencies) and every hop limit (non-positive ones read as the default), the paths, their kind, length, hop directions and technologies, Connected, Direct and the summary's counts are those of a brute-force enumeration of simple paths. |
| `TestRecommendationsFollowTheirRulesProp` | `internal/domain/fleet` | TestRecommendationsFollowTheirRulesProp: for any offers (none, one or many events, operations and agent surfaces; events consumed or not; surfaces of every authority; a provider with and without owners) each integration recommendation is the one its rule states, in order. |

## Model-based coverage

Every package under `internal/domain/*` and the main use-case service, sorted into the fleet rule's classes
(A stateful aggregate -> model-based test; B pure policy -> Hughes properties; C projection -> replay; D decoder
-> fuzz; E nothing to test).

| Package | Class | Why | Tests |
|---|---|---|---|
| `internal/domain/snapshot` | A | The Snapshot aggregate: `Request`/`RequestBy`, `Start`, `Complete`, `Fail` over pending -> importing -> completed \| failed, with `State`/`Rehydrate` | `TestSnapshotModelProp` + `TestSnapshotModelPropCoverage` (model-based); `TestRequestRejectsBlankIDProp`, `TestNewInitiatorProp`, `FuzzNewInitiator`, `FuzzRequestBy` |
| `internal/domain/bundle` | B (+D) | `bundle.New` is a validating factory of an immutable value (no commands); `Digest` an algebraic identity | wave 1 properties + `FuzzBundleNew`; new `TestNewTotalSizeBoundary` (exact `MaxTotal`) |
| `internal/domain/finding` | B | `Evaluate` is a pure function of a landscape (rules -> sorted, unique findings) | wave 1 `TestEvaluateProp` (idempotence, order independence, well-formedness) and a restated-rule oracle |
| `internal/domain/landscape` | B (+D) | `Build` is a pure derivation of immutable inputs; versions, CloudEvents types and classification are value parsers | wave 1 order/round-trip properties + `FuzzTypeParts`, `FuzzVersions` |
| `internal/domain/fleet` | B/C (+D) | The served read model: `fleet.Build` projects a landscape once per snapshot (immutable, ADR 0003); the `Index` queries (impact, graph, search, diff) are pure | wave 1 impact/graph/target properties + fuzz; `TestDiffOfPredictsTheEditProp` (metamorphic + inverse); `TestPathsBetweenMatchTheBruteForceReferenceProp` (reference model of the connection paths) and `TestRecommendationsFollowTheirRulesProp`; golden briefings of every resource and integration options of every pair (MUTATION.md). Replay/duplicate-event properties do not apply: nothing consumes events (no Kafka, ADR 0001) and a snapshot is built in one pass |
| `internal/application/usecases` (Service + SnapshotRequester) | A (service) | The import queue: request (REST/MCP, keyed), schedule, run, fail-stale, prune, push bundle | `TestImportServiceModelProp` + `TestImportServiceModelPropCoverage` (model-based); paging properties + `FuzzPageListCursor` |

### `TestSnapshotModelProp` (class A, `internal/domain/snapshot`)

- Model `snapModel`: status enum, the three stamps as UTC instants, id/key/initiator, the sources and stats of a
  completed import and the reason of a failed one. Predictions are written from ADR 0003 in rule order (status,
  then sources / reason, then clock), never from the aggregate's state.
- Actions: `request` (valid and blank ids: `ErrMissingID`, no snapshot), `start`, `complete` (0-3 sources with and
  without a real ecosystem source, a nil list), `fail` (blank, whitespace and NBSP reasons), `observe`. Every clock
  is drawn at a boundary (-2 s, -1 ns, 0, +1 ns, +3 s from the request or the start) in any zone. Illegal commands
  are always generated (Start on importing/terminal, Complete on pending/terminal, Fail on terminal) and must
  answer the documented error (`errors.Is`) and leave every getter unchanged.
- Postconditions on every getter after every command (one view struct, `reflect.DeepEqual`), plus caller-side
  aliasing (editing the sources slice passed to `Complete`, or one returned by `Sources()`/`State()`, changes
  nothing).
- Invariant: getters equal the model, `Rehydrate(State())` equals the snapshot and `State()` round-trips, stamps
  are ordered.
- Coverage twin: every action ran, the states importing/completed/failed were reached and every outcome happened
  (`start:ok/invalid/skew`, `complete:ok/invalid/nosources/skew`, `fail:ok-pending/ok-importing/invalid/noreason/skew`,
  `request:ok/blank`); 200 consecutive runs at the default 100 checks pass.
- Upgrade over wave 1: the old harness predicted refusals from the aggregate's own `State()` (start time,
  requested time), had no coverage assertion, no `request`/`observe` actions, sources only ever had the ecosystem
  entry first, and clocks were whole seconds (no exact-boundary draws).

### `TestImportServiceModelProp` (application layer, `internal/application/usecases`)

- Runs the real `usecases.Service` and a `SnapshotRequester` (the MCP write path, ADR 0007) over the in-memory
  snapshot store and bundle store, with retention 2, the default stale-after (30 min) and back-off (15 min).
- Model `svcModel`: snapshots by id with request order, status, stamps, key and initiator; every id already
  answered; the pushed bundles; whether the sources or the store are down.
- Actions: `request` (REST or MCP, keys "", k1, k2), `cycle` (request + run, the happy path that makes retention
  pruning reachable), `schedule` (interval 0, 10 min, 1 h), `run`, `crash` (a worker claims and dies), `failStale`,
  `advance` (0 s .. 30 min + 1 s, including the back-off and stale boundaries), `outage` (sources and/or store
  down), `push` (two applications x two versions x two contents x three keys).
- Idempotency: a key that created a listed snapshot replays it (`replayed=true`, same id and current state) and
  queues nothing; a request while an import is in flight joins it; an MCP request that joins or replays records no
  attribution. A bundle key replays the same receipt (same `receivedAt`) and stores nothing; the same key with
  another body is `ErrIdempotencyKeyReused`; the same version with another content `ErrBundleVersionExists`; the
  same content without a key answers the stored receipt, not replayed.
- Events: the service publishes none (PostgreSQL only, no Kafka/CloudEvents in v1, ADR 0001/0003), so "no second
  event" is checked as "no second snapshot queued and no second bundle stored" after every step; there is no
  CloudEvents type/subject/count to compare.
- Invariant: the listed snapshots are exactly the model's, newest request first, each in the predicted state
  (stamps, attribution, failure cause, stats/sources only when completed); at most one import in flight; the
  newest bundle of each application is the model's. Ids are minted by the service: the model asserts they are fresh.
- Coverage twin pools three `rapid.Check` runs and requires 25 outcomes (`rest|mcp:new/replay/join`,
  `schedule:off/active/fresh/backoff/new`, `run:empty/completed/pruned/down/savefail`, `crash:empty/claimed`,
  `stale:none/failed`, `push:new/replay/reused/exists/same`) and the queue states idle/pending/importing;
  300 consecutive runs pass.

### Hand mutations (each property failed and shrank, then reverted; applied with `go test -overlay`)

| Mutant | Killed by |
|---|---|
| `Fail` accepts only pending (drop `&& s.status != Importing`) | `TestSnapshotModelProp` |
| `Complete` keeps the caller's sources slice | `TestSnapshotModelProp` |
| `Fail` stores the trimmed reason | `TestSnapshotModelProp` |
| `hasEcosystem` ignores the repository | `TestSnapshotModelProp` |
| key replay answers `replayed=false` | `TestImportServiceModelProp` |
| `RequestImportInitiatedBy` drops the initiator | `TestImportServiceModelProp` |
| schedule back-off after a completed (not failed) import | `TestImportServiceModelProp` |
| `PushBundle` answers the new receipt for stored content | `TestImportServiceModelProp` |
| memory `Prune` keeps old failed snapshots | `TestImportServiceModelProp` |
| `DiffOf` reports a changed id as added | `TestDiffOfPredictsTheEditProp` |
| `DiffOf` relationships removed computed backwards | `TestDiffOfPredictsTheEditProp` |

## Not covered, and why

- Every class-A package has a model-based test (table above); there are no Kafka consumers.
- Projector replay and database-backed behaviour: integration tests (testcontainers) cover them.

## Findings

- Fixed (kit): `decodeStrict` (A2A skills) used `dec.More()` to reject trailing data, which is false before a closing bracket, so `{}}` was accepted; the second token must now be EOF. Seed-free regression: `FuzzDecodeStrictAcceptsOnlyOneJSONValue` seeds `{}}` and `{}]`.
- Observation O1 (not changed): `bundle.Digest` hashes `<sha256(content)>  <name>\n` lines, so a file name holding a newline plus a forged line can collide with a different file set (e.g. {a:c1,b:c2} and {"a\\n<sha(c2)>  b":c1}). Bundle.New accepts such names. Digest is the idempotency/immutability identity of a pushed bundle; fixing it changes stored digests (contract). The digest property therefore draws names without newlines.
- Observation O2 (not changed): `bundle.New` refuses any file name starting with `..` (e.g. `..-notes.txt`) as a parent path, although it is a clean relative path.
- Observation O3 (not changed): `landscape.IsVersion`/bundle version accepts `+1.0.0`, `01.0.0` and pre-release text with `/`, newlines or `..` (`1.0.0-../x`); the version is stored verbatim.
- Observation O4 (not changed): `POST /v1/system-bundles` decodes the body with a single `Decode`, so trailing data after the JSON document (`{...}}`, `{...} garbage`) is accepted and ignored, unlike the A2A decoder; changing it is a contract change.
- Observation O5: the fuzz oracle for `documentHeader` allows inner spaces in a quoted value (`asyncapi:0 "` yields `0 `); checked only that quotes are stripped.
- Observation O6 (not changed): `Snapshot.Fail` checks the clock against the request time, not the start time, so an
  importing snapshot can be failed at an instant before it started (`completedAt < startedAt`), although
  `ErrClockSkew` says "a transition cannot happen before the previous one" and `Complete` does compare with the
  start. Production clocks only move forward, so it needs a skewed clock; refusing it would add a new error on an
  existing path (visible behaviour). `TestSnapshotModelProp` pins the current rule (and draws exactly that case).
- Observation O7 (oracle fix, code unchanged): the nightly fuzz found `FuzzParseURIs` failing on
  `iqvo-assets-control://systems/\xc2/specifications/\x92`. The oracle checked control characters over
  `sysID+kind` concatenated, and the two lone bytes join into U+0092 (a C1 control) that neither part holds.
  `parseSpecificationURI` validates each part as its own argument (`optionalID`, the tools' rule), so the oracle
  now checks each part separately; the input is kept as a regression seed. Lone invalid UTF-8 bytes in an id are
  accepted as before (`optionalID` only refuses control runes; over JSON-RPC they arrive as U+FFFD anyway).
- Not applicable here: no Kafka consumers or CloudEvents handlers (the service is an importer with REST, MCP and A2A inbound adapters), no aggregates with a repository beyond the Snapshot lifecycle and the import queue (one model test each); the one write over MCP/A2A is request_snapshot_refresh.
