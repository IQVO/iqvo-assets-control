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
| `TestImportQueueProp` | `internal/application/usecases` | TestImportQueueProp: random request / run / outage sequences keep one import in flight, replay keys and end every claimed import completed or failed as the sources allow. |
| `TestPageListWalkReassemblesTheCollectionProp` | `internal/application/usecases` | TestPageListWalkReassemblesTheCollectionProp: walking a collection page by page with any limit yields every item exactly once, in order, each page at most limit long, the cursor empty exactly on the last page. |
| `TestPageListCursorSurvivesInsertionsProp` | `internal/application/usecases` | TestPageListCursorSurvivesInsertionsProp: a cursor resumes after the item it names, wherever that item now sits, so items added in front of it never repeat or skip an item. |
| `TestNewPageRequestProp` | `internal/application/usecases` | TestNewPageRequestProp: a limit is valid exactly in 0..500, a cursor in at most 1024 bytes, a cursor without a limit gets the default, and the request is paged exactly when it asks for a limit or a cursor. |
| `TestSnapshotLifecycleProp` | `internal/domain/snapshot` | TestSnapshotLifecycleProp: random Start/Complete/Fail sequences follow the lifecycle, refusals change nothing, and a completed or failed snapshot is terminal. |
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

## Not covered, and why

- Aggregates and consumers not listed above have example and BDD tests only; they are the next targets.
- Projector replay and database-backed behaviour: integration tests (testcontainers) cover them.

## Findings

- Fixed (kit): `decodeStrict` (A2A skills) used `dec.More()` to reject trailing data, which is false before a closing bracket, so `{}}` was accepted; the second token must now be EOF. Seed-free regression: `FuzzDecodeStrictAcceptsOnlyOneJSONValue` seeds `{}}` and `{}]`.
- Observation O1 (not changed): `bundle.Digest` hashes `<sha256(content)>  <name>\n` lines, so a file name holding a newline plus a forged line can collide with a different file set (e.g. {a:c1,b:c2} and {"a\\n<sha(c2)>  b":c1}). Bundle.New accepts such names. Digest is the idempotency/immutability identity of a pushed bundle; fixing it changes stored digests (contract). The digest property therefore draws names without newlines.
- Observation O2 (not changed): `bundle.New` refuses any file name starting with `..` (e.g. `..-notes.txt`) as a parent path, although it is a clean relative path.
- Observation O3 (not changed): `landscape.IsVersion`/bundle version accepts `+1.0.0`, `01.0.0` and pre-release text with `/`, newlines or `..` (`1.0.0-../x`); the version is stored verbatim.
- Observation O4 (not changed): `POST /v1/system-bundles` decodes the body with a single `Decode`, so trailing data after the JSON document (`{...}}`, `{...} garbage`) is accepted and ignored, unlike the A2A decoder; changing it is a contract change.
- Observation O5: the fuzz oracle for `documentHeader` allows inner spaces in a quoted value (`asyncapi:0 "` yields `0 `); checked only that quotes are stripped.
- Observation O6 (not changed): `parseSpecificationURI`/`parseSystemURI` accept invalid UTF-8 in the system id and kind (`iqvo-assets-control://systems/\xc2/specifications/\x87`). Ids are opaque catalog keys with no charset grammar anywhere (REST passes `PathValue` straight to the lookup, `optionalID` only bounds length and refuses control characters), so such a URI is well-formed and resolves to resource-not-found. Found by the nightly fuzz: the oracle concatenated id and kind, and the two stray bytes `\xc2` + `\x87` form the C1 control U+0087; it now checks each part on its own. Not a parser bug; the crasher is kept as a seed.
- Not applicable here: no Kafka consumers or CloudEvents handlers (the service is an importer with REST, MCP and A2A inbound adapters), no aggregates with a repository beyond the Snapshot lifecycle and the import queue (one model test each); the one write over MCP/A2A is request_snapshot_refresh.
