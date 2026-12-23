# Roadmap

Task and milestone IDs are immutable. Removed IDs are not reused.

## Status vocabulary

| Status | Meaning |
|---|---|
| Proposed | Scope exists but is not approved for implementation. |
| Ready | Dependencies and decisions are complete. |
| In progress | Implementation has begun. |
| Blocked | A recorded external decision or dependency prevents progress. |
| Complete | Acceptance criteria and verification gates have passed. |

## M21 — IAM Identity Center application settings

In progress. The owner approved both grant ownership models on 2026-12-22. All three resources use the shared SSO Admin client. Verify the examples, read-only import, drift detection, in-place updates, replacement and scoped deletion. Build and static checks precede owner acceptance. Focused mocked and Framework tests follow acceptance.

- M21-T01 — Manage one application grant per application ARN and grant type. Support authorization code, JWT bearer, refresh token and token exchange. Preserve unrelated types.
- M21-T02 — Manage the IAM authentication method for one application. Ignore formatting-only actor policy changes.
- M21-T03 — Manage the complete grant set by application ARN. Verify import, additions, changes, removal by omission or false, empty state, partial failures and destroy. Warn against combining M21-T01 and M21-T03 on one application.

## M20 — Provider logging

Complete for v0.4.14. The owner accepted the [logging contract](overview.md#provider-logging) on 2026-12-14. Fixture-free checks cover caller propagation, outcomes, retries, throttling, pagination and exclusion of sensitive fields.

- M20-T01 — Log provider, resource and data-source actions and results with a stable receiver and method in `caller`.
- M20-T02 — Trace Connect and Directory Service Data request attempts and results using safe metadata.
- M20-T03 — Log discovery and reconciliation decisions, adoption, import and membership confirmation.

## M19 — Standard queue discovery

### M19-T01 — List standard Amazon Connect queues

Complete for v0.4.14. The owner accepted [standard queue discovery](data-sources/connect_queues.md) on 2026-12-14. Framework and mocked-client tests cover registration, standard-only requests, exact tags, case-sensitive substring filtering, sorted summaries, pagination, empty lists and failures.

## M17 — Idempotent Connect provisioning

- Phase: accepted and locally verified on 2026-12-03 for v0.4.11. Mocked lifecycle tests, focused race tests, build, lint, and reproducible reference generation passed. A Terraform 1.14 loopback Connect fixture verified adoption, creation, reconciliation, an empty second plan, and destroy retention. No live AWS calls.
- M17-T01 — Provision a Connect user by username. Verify an exact existing username can be adopted, an absent username is created, a subsequent plan is empty, and destroying the Terraform resources retains the adopted user.
- M17-T02 — Provision a quick connect by name and expose its ID to the queue association resource. Verify adoption and creation, stable IDs, an empty subsequent plan, and preservation of the adopted quick connect on destroy.
- M17-T03 — Adopt a user with only the instance ID and username plus the opt-in flag. Accepted on 2026-12-06. Verify that omitted profiles and tags are preserved, a subsequent plan is empty, and a missing user reports the profile inputs needed for creation. Release verification is fixture-based.
- M17-T04 — Allow explicit deletion of adopted or imported users and quick connects. Accepted on 2026-12-06. Verify removal retains the AWS object by default and deletes it after a separate apply saves `destroy_adopted = true`. Verify clearing the opt-in restores retention. Release verification is fixture-based.
- Both tasks depend on the shared Connect client. Both support explicit import, require opt-in for first-apply adoption, and retain imported objects on destroy. One Terraform address owns each remote object.
- Verify build, lint, schema generation, and examples before operator acceptance. Add focused mocked lifecycle and Framework tests after acceptance. Live AWS verification requires an owner-authorized fixture.

## M16 — Directory Service Data group membership

### M16-T01 — Manage one direct grant

- Complete. Owner accepted the preview and authorized release on 2026-12-01.
- Mocked Framework lifecycle tests cover read-only import, recreation after external removal, preservation of unrelated members on destroy, SID mismatches, and read failures. Lookup tests cover trusted-domain scope and pagination.
- The owner reported successful operation. Automated verification uses local fixtures.

## M15 — AWS provider tagging conventions

### M15-T01 — Provider tag configuration and data-table lifecycle

- Status: Complete locally; fixture-free verified, prepared for PR on `feat/aws-style-tagging`, unreleased.
- Goal: implement the owner-approved HashiCorp AWS provider tagging conventions.
- Scope: provider `default_tags` and `ignore_tags` blocks; data-table resource `tags` and computed `tags_all`; create, in-place update, drift, import, examples, and generated references.
- Constraints: preserve existing table/default/record behavior; no tagging of association edges, records, or parent hours resources; no AWS calls, credentials, publication, or upstream-scale generators.
- Acceptance criteria: resource tags override defaults; ignored and AWS system tags are preserved; refresh discovers non-ignored drift; import reconstructs tags; tag removal and default changes reconcile in place; identical explicit/default values do not cause perpetual diffs; unknown plan values defer safely.
- Roles: main agent, explorer, executor_light, tester.
- Dependencies: existing data-table resource and configured shared Connect client.
- Verification gates: primary-source API evidence, mocked lifecycle and Framework tests, full tests, focused race tests, formatting, lint, build, deterministic documentation generation, diff review.
- Blockers: live service behavior remains unverified. CloudFormation documents mutable tags, while Connect's tagging/IAM resource lists omit data tables; TagResource/UntagResource integration is fixture-free verified.
- Parallel boundaries: provider/configuration and service lifecycle have separate ownership; independent testing follows integration; only the main agent edits continuity files.

Verification on 2026-10-13: full mocked/Framework tests, focused race suites, formatting, build, lint with zero issues, two identical generated-reference runs, independent lifecycle review, and whitespace checks passed. Default removal with omitted resource tags and known empty `tags_all` is covered. No AWS account calls were made.

## M14 — Data-table DEFAULT apply consistency

### M14-T03 — Read defaults by attribute and empty primary values

- Status: Complete (2026-10-09).
- Goal: discover defaults without scanning ordinary record values.
- Scope: replace table-value listing with BatchDescribeDataTableValue for every remote non-primary attribute, using explicit empty primary values; migrate mocks and regressions.
- Constraints: record resource unchanged; preserve import, authoritative ownership, drift, and lock handling; no agent-run AWS calls.
- Acceptance: existing defaults and locks are mapped; exact observed `Value not found.` means absence; all other failures and malformed/incomplete replies return diagnostics; unconfigured remote defaults remain discoverable.
- Verification: targeted regressions, full tests, formatting, lint, generation, independent testing, SDK request serialization review.
- Blockers: none for local implementation. Contract limitation: missing-value classification depends on an observed message; AWS supplies no structured per-item failure code.

Verification on 2026-10-09: targeted regressions failed before the implementation and passed afterward; full tests, formatting, lint (zero issues), generation with no reference diff, independent focused verification, and offline pinned-SDK serialization validation passed. No agent-run AWS calls were made. Targeted-read changes remain uncommitted and unreleased.

### M14-T02 — Discover defaults by primary-value absence

- Status: Complete (2026-10-09).
- Goal: discover stored defaults on refresh so subsequent applies do not attempt duplicate creation.
- Scope: remove table-value record-ID filtering and classify defaults by empty primary values; paginated mocked lifecycle regressions.
- Constraints: no AWS calls; keep non-default record resource behavior unchanged; preserve authoritative default ownership.
- Acceptance: arbitrary or omitted default record IDs are accepted; records with primary values are excluded; repeated apply does not recreate existing defaults; update and deletion use remote locks.
- Verification: regressions fail before fix and pass after; full unit suite, formatting, lint, generation, independent testing.
- Blockers: none for local implementation. Owner-run CLI returned the expected default with a UUID record ID and null primary values, confirming the previous response gate excluded it; live verification of the corrected provider remains supplementary.

Verification on 2026-10-09: pagination/classification regression failed before the fix and passed afterward; full unit suite, independent focused testing, formatting, lint (zero issues), generation with no reference diff, and whitespace checks passed. Follow-up changes remain uncommitted and unreleased; no agent-run AWS calls were made.

### M14-T01 — Preserve successfully applied defaults

- Status: Complete (2026-10-09).
- Goal: prevent a successful data-table Create or Update from returning null instead of configured DEFAULT values.
- Scope: table resource apply state, DEFAULT response mapping, mocked regression tests.
- Constraints: no AWS calls; ordinary Read remains authoritative; preserve unrelated work.
- Acceptance: Create retains `DisasterEnabled = "false"` after an empty immediate read; optional record IDs do not discard identifiable defaults; Update retains planned defaults.
- Verification: focused regressions, full unit tests, formatting, lint, deterministic generation.
- Blocker: exact production AWS response has not been captured; root cause of missing defaults remains uncertain.

Verification on 2026-10-09: regressions failed before the fix and passed afterward; full unit suite, independent focused verification, formatting, lint (zero issues with writable cache), and clean reference generation passed. No AWS calls were made. Changes remain local and unreleased.

## M13 — AWS API optionality alignment

### M13-T01 — Optional hours override type

- Status: Complete.
- Goal: allow hours overrides to omit `override_type` without assuming an AWS default.
- Scope: optional/computed schema, request omission, returned type normalization, mocked tests, generated documentation.
- Constraints: retain explicit enum validation and stored type when configuration removes the attribute; preserve created identity if readback fails; no real AWS calls.
- Acceptance criteria: omitted creation delegates type selection to AWS and reads the result into known state; explicit types remain supported; absent API types map to null.
- Dependencies: existing hours override lifecycle; independent of the proposed M11 redesign.
- Verification gates: focused mocked/Framework tests, formatting, full unit tests, lint, deterministic generation.
- Blockers: none.

Verification on 2026-10-06: full unit tests, focused independent override tests, formatting, lint with zero issues, and two deterministic documentation generations passed. No real AWS calls were made.

## M0 — Provider bootstrap

Goal: replace scaffold identity and example connectivity with a minimal, testable AWS provider foundation.

Status: Complete.

### M0-T01 — Fix the public contract

- Status: Complete.
- Goal: apply the decided provider source address, Terraform type name, Go module path, minimum Terraform version, and minimum Go version.
- Scope: naming and compatibility decisions only.
- Constraints: do not publish or preserve accidental `scaffolding_*` contracts.
- Acceptance criteria: the source address is `registry.terraform.io/hans-m-song/awscontrib`; the type name is `awscontrib`; the module is `github.com/hans-m-song/terraform-provider-awscontrib`; Terraform 1.0+ and Go 1.26 are documented; README, modules, server address, tests, examples, and generator naming agree.
- Roles: architect, main agent.
- Dependencies: none.
- Verification gates: repository-wide search finds no unintended scaffold identity; documentation is internally consistent.
- Blockers: none.
- Parallel boundaries: AWS configuration research may proceed; identity edits must remain centralized.

### M0-T02 — Establish AWS configuration

- Status: Complete.
- Goal: configure AWS SDK for Go v2 and expose a pointer-typed client factory to services.
- Scope: initial region, AWS shared configuration and credentials files, explicit `profile` selection, diagnostics, provider tests, and documentation.
- Constraints: no custom credential store; no unsupported promise of parity with every `aws` provider option.
- Acceptance criteria: configuration creates the intended AWS SDK config, standard INI files and explicit profile selection work, offline validation handles nil provider data, and tests cover configuration diagnostics.
- Roles: executor, tester.
- Dependencies: `M0-T01`.
- Verification gates: unit tests, framework provider tests, `make test`, `make lint`.
- Blockers: none. At implementation time, document a brief support comparison and select the most well-supported maintained option, preferring stable AWS SDK for Go v2 APIs. Assume-role, custom endpoints, custom retries, and user-agent configuration are outside the MVP unless required by the selected integration.
- Parallel boundaries: service interfaces may be designed against an abstract factory; concrete provider wiring waits for this task.

### M0-T03 — Introduce service boundaries

- Status: Complete.
- Goal: separate provider registration, AWS connections, and Amazon Connect behavior.
- Scope: create `internal/conns`, `internal/service/connect`, and explicit data-source registration.
- Constraints: no reflection, generated registration, or premature general-purpose helper packages.
- Acceptance criteria: dependency rules in `docs/structure.md` are enforced by package imports and tests.
- Roles: executor, tester.
- Dependencies: `M0-T01`, coordinated with `M0-T02`.
- Verification gates: `go test ./...`, lint, and import-cycle check through successful build.
- Blockers: none.
- Parallel boundaries: package skeleton and service contract tests can proceed independently of final provider wiring.

## M1 — Amazon Connect queue/quick-connect association

Goal: manage a set of queue-to-quick-connect associations per Terraform resource with safe same-process concurrency.

Status: Complete.

### M1-T01 — Define the association contract

- Status: Complete.
- Goal: define schema, identity, lifecycle, absence semantics, concurrency boundaries, and import format.
- Scope: required `instance_id`, `queue_id`, and `quick_connect_id`; replacement-only identity; one edge per resource.
- Constraints: AWS exposes no association object or identifier; the resource must not claim ownership of the queue's complete association set.
- Acceptance criteria: create uses `AssociateQueueQuickConnects`; read paginates `ListQueueQuickConnects`; delete uses `DisassociateQueueQuickConnects`; absent membership removes state; mutations serialize per instance/queue within one provider process.
- Roles: architect, project analyst, main agent.
- Dependencies: `M0-T01`.
- Verification gates: contract checked against current primary AWS API documentation and Terraform Framework resource conventions.
- Blockers: none.
- Parallel boundaries: implementation may proceed after this contract; import encoding remains internal until documented before release.

### M1-T02 — Implement the association resource

- Status: Complete.
- Goal: implement configuration, schema, lifecycle, import, registration, and queue-scoped mutation coordination.
- Scope: AWS SDK for Go v2 Connect client, narrow test interface, composite identity, membership reconciliation, and actionable diagnostics.
- Constraints: one API ID per mutation even though AWS permits batches; serialize only queues sharing `{instance_id, queue_id}`; do not retry all client errors.
- Acceptance criteria: create is membership-idempotent; read exhausts pagination and removes absent state; delete tolerates absent membership; replacement occurs for identity changes; import populates all required attributes.
- Roles: executor, main agent.
- Dependencies: `M0-T02`, `M0-T03`, `M1-T01`.
- Verification gates: focused unit and Framework tests pass.
- Blockers: none.
- Parallel boundaries: examples may be drafted against the frozen schema; generated docs wait for compiled implementation.

### M1-T03 — Test concurrency and failure semantics

- Status: Complete.
- Goal: verify queue-scoped serialization, independent-queue parallelism, pagination, drift, and uncertain outcomes without AWS fixtures.
- Scope: deterministic fake Connect client tests and Framework schema/import tests.
- Constraints: do not claim cross-process serialization; real-AWS tests are supplementary only.
- Acceptance criteria: tests demonstrate that same-queue mutations do not overlap, different queues are not globally locked, all pages are searched, and absent associations converge cleanly.
- Roles: tester, executor.
- Dependencies: `M1-T02`.
- Verification gates: race-enabled focused tests where practical, full unit suite, lint, and build.
- Blockers: none.
- Parallel boundaries: independent test review begins after the implementation checkpoint.

### M1-T04 — Document and verify the resource

- Status: Complete.
- Goal: provide an example, import syntax, generated reference documentation, and reproducible repository verification.
- Scope: schema descriptions, resource example, import example, generated docs, README alignment, log, and handoff.
- Constraints: generated reference files are not hand-edited; no credentials or real identifiers.
- Acceptance criteria: a clean second generation, build, unit tests, lint, and documentation review pass; lack of real-AWS fixture is disclosed.
- Roles: executor, scribe, tester, main agent.
- Dependencies: `M1-T02`, `M1-T03`.
- Verification gates: `make generate`, generated-diff inspection, `make test`, `make lint`, and build.
- Blockers: none.
- Parallel boundaries: maintained documentation and examples can be prepared independently; final generation and handoff are serialized.

### M1-T05 — Batch queue quick-connect associations

- Status: Complete.
- Goal: reduce Amazon Connect request pressure by managing an unordered set of quick-connect IDs per queue.
- Scope: replace the unpublished singular resource contract with `awscontrib_connect_queue_quick_connect_associations`; use required `quick_connect_ids` set semantics; batch associate and disassociate requests in groups up to the documented 50-ID API limit; use colon-delimited composite import with a comma-delimited, canonical ID suffix; recognize `TooManyRequestsException` during reconciliation; update tests, examples, generated references, and maintained documentation.
- Constraints: the resource owns only its declared association subset and must preserve unrelated remote associations; overlapping ownership across resources is unsupported; provider retry configuration remains unchanged; no real AWS calls or acceptance-fixture claims.
- Acceptance criteria: create and delete batch the declared IDs; read detects partial and total drift without adopting unrelated associations; import validates and canonicalizes all IDs; deterministic tests cover throttling, batching, pagination, drift, import, and same-queue concurrency.
- Roles: main agent, executor, tester.
- Dependencies: `M1-T04`.
- Verification gates: focused race tests, complete unit tests, build, lint, generation, generated-diff check, and independent tester report.
- Blockers: none.
- Parallel boundaries: resource lifecycle/schema edits may proceed independently from maintained documentation until provider registration and generated documentation integration.

### M1-T06 — Accept unknown quick-connect IDs during planning

- Status: Complete.
- Goal: allow `quick_connect_ids` to reference computed IDs of quick connects created in the same Terraform operation.
- Scope: make set validation preserve Terraform null and unknown semantics; continue validating every known quick-connect ID as a UUID; add regression coverage for unknown elements and known invalid values.
- Constraints: do not weaken apply-time behavior or introduce configuration workarounds; no provider retry changes; no real AWS calls.
- Acceptance criteria: planning a nonempty set containing unknown string elements produces no value-conversion diagnostic; known invalid UUIDs and an empty set still produce diagnostics; known valid values retain existing lifecycle behavior.
- Roles: main agent, executor, tester.
- Dependencies: `M1-T05`.
- Verification gates: focused unit and race tests, complete unit suite, build, lint, generated-document drift review, and independent tester report.
- Blockers: none.
- Parallel boundaries: implementation and tests share one file pair and remain one ownership unit; independent verification follows the implementation checkpoint.

## M2 — Amazon Connect plural discovery

Status: Complete. The owner accepted all four data sources on 2026-11-28. Fixture-free Framework and mock tests cover registration, filtering, pagination, empty results and errors. The release target is v0.4.9.

| Task | Deliverable | Verification |
|---|---|---|
| M2-T01 | Instance-scoped plural schema and filters | Review the schemas and examples for all four data sources. |
| M2-T02 | Quick-connect discovery | Inspect type filtering, literal name matching and tag searches. |
| M2-T03 | Examples and generated references | Generate twice and compare output. |
| M2-T04 | Fixture-free verification | After batch acceptance, cover filtering, complete pagination, errors, empty results, sorting and provider registration. |
| M2-T05 | Routing profile discovery | Inspect name and tag filters and routing profile summaries. |
| M2-T06 | Security profile discovery | Inspect name and tag filters and security profile summaries. |
| M2-T07 | User discovery | Inspect username, first-name, last-name and tag filters and user summaries. |

The four queries use optional exact tag pairs, case-sensitive literal substring filters, complete internal pagination, and results sorted by remote ID. See [the discovery contract](overview.md#connect-discovery). Existing upstream singular lookups cover exact names and IDs. The batch depends on the existing provider registration and shared Connect client.

## M3 — Initial release readiness

Goal: prepare the implemented provider for a verifiable `v0.1.0` release without publishing it.

Status: Complete.

### M3-T01 — Correct repository and release metadata

- Status: Complete.
- Goal: remove stale scaffold maintenance metadata while retaining valid upstream attribution.
- Scope: CODEOWNERS, community guidance, changelog, provider installation examples, and release configuration cleanup.
- Constraints: preserve MPL-2.0 and inherited IBM/HashiCorp notices; do not inspect signing secrets or publish artifacts.
- Acceptance criteria: repository ownership signals identify this project rather than HashiCorp; `0.1.0` changes and installation source are documented; release metadata is internally consistent.
- Roles: executor, main agent.
- Dependencies: `M1`.
- Verification gates: repository search, documentation review, and GoReleaser configuration check.
- Blockers: none.
- Parallel boundaries: CI and generator corrections may proceed independently.

### M3-T02 — Repair fixture-free CI and documentation generation

- Status: Complete.
- Goal: make automated verification accurately exercise the implemented packages and reproduce generated reference documentation.
- Scope: CI job names and commands, Terraform compatibility matrix, tfplugindocs configuration, and generation checks.
- Constraints: no real AWS calls; do not represent unit tests as acceptance tests; generated reference files remain generated outputs.
- Acceptance criteria: CI runs the complete unit suite and focused race tests without `TF_ACC`; `make generate` succeeds twice without tracked drift; the provider namespace remains `hans-m-song/awscontrib`.
- Roles: explorer, executor, tester, main agent.
- Dependencies: `M1-T04`.
- Verification gates: workflow review, tests, race tests, lint, build, and two clean generations.
- Blockers: current local generation fails during provider schema loading and requires root-cause correction.
- Parallel boundaries: generator investigation is read-only until its cause is isolated; metadata edits do not touch generator code.

### M3-T03 — Complete pre-release verification

- Status: Complete.
- Goal: validate unsigned artifacts and identify the remaining owner-only signing and publication steps.
- Scope: formatting, tests, race tests, lint, build, module tidiness, generated documentation, GoReleaser check, and unsigned snapshot inspection.
- Constraints: no signing-key inspection, AWS calls, commit, tag, push, GitHub release, or Registry publication.
- Acceptance criteria: all repository-controlled gates pass; remaining external steps are explicit and limited to signed release execution and publication authorization.
- Roles: tester, main agent.
- Dependencies: `M3-T01`, `M3-T02`.
- Verification gates: independent tester report and final diff audit.
- Blockers: none after dependencies.
- Parallel boundaries: unsigned packaging may run after source and documentation generation are stable.

## M4 — Connect lifecycle and exact lookups

Goal: support in-place queue association changes and exact lookup of Connect phone numbers and contact-flow modules.

Status: Complete.

### M4-T01 — Freeze in-place association reconciliation

- Status: Complete.
- Goal: change `quick_connect_ids` without replacing the Terraform resource.
- Scope: prior-state, planned-state, and complete remote-membership reconciliation under the existing queue coordinator.
- Constraints: preserve unrelated remote associations; retain replacement for `instance_id` and `queue_id`; batch requests in groups of at most 50; do not claim transactional or cross-process behavior.
- Acceptance criteria: additions are `planned - remote`; removals are `(prior - planned) intersect remote`; removed owned IDs are disassociated, unchanged IDs are untouched, and unrelated IDs remain associated. A failed batch returns a diagnostic without writing planned state; a later refresh exposes any partial remote completion.
- Roles: main agent, executor, tester.
- Dependencies: `M1-T06`.
- Verification gates: schema tests, differential lifecycle tests, batching tests, partial-failure tests, focused race tests, full unit suite, build, and lint.
- Blockers: none.
- Parallel boundaries: implementation and its fake-client tests are one ownership unit.

### M4-T02 — Implement in-place association updates

- Status: Complete.
- Goal: implement the `M4-T01` contract.
- Scope: remove replacement semantics from `quick_connect_ids`, add `Update`, and retain unknown-value behavior during planning.
- Constraints: no provider retry or mode settings; no real AWS calls.
- Acceptance criteria: plans can add and remove IDs in place, update reconciliation is idempotent, and existing create/read/delete/import behavior remains compatible.
- Roles: executor, tester, main agent.
- Dependencies: `M4-T01`.
- Verification gates: focused and full tests, race tests, build, lint, and generated documentation review.
- Blockers: none.
- Parallel boundaries: lookup data-source implementation may proceed independently after shared client interfaces are coordinated.

### M4-T03 — Implement exact phone-number lookup

- Status: Complete.
- Goal: add `awscontrib_connect_phone_number`, selected by a full phone number.
- Scope: required `instance_id` and E.164 `phone_number`; computed remote ID and summary attributes returned by `ListPhoneNumbersV2`.
- Constraints: use the API prefix only to reduce candidates, then require exact equality client-side after complete pagination; the API prefix length limit means a longer configured number must use a safe prefix no longer than the documented maximum; do not select an ambiguous result.
- Acceptance criteria: zero exact matches produce a not-found diagnostic, multiple exact matches produce an ambiguity diagnostic, one exact match populates deterministic state, and pagination and AWS errors are tested.
- Roles: executor, tester, main agent.
- Dependencies: `M0-T02`, `M0-T03`.
- Verification gates: narrow-client unit tests, Framework schema/configuration tests, full unit suite, build, and lint.
- Blockers: none.
- Parallel boundaries: independent from association reconciliation except for provider registration and the Connect client factory.

### M4-T04 — Implement exact contact-flow-module lookup

- Status: Complete.
- Goal: add `awscontrib_connect_contact_flow_module`, selected by exact name.
- Scope: required `instance_id` and `name`; computed fields available from the selected module returned by the current AWS API.
- Constraints: paginate the selected search/list operation completely and enforce exact client-side equality; do not add the already-available contact-flow lookup.
- Acceptance criteria: zero and multiple exact matches produce diagnostics, one exact match populates state, and pagination, mapping, nil configuration, and AWS errors are tested.
- Roles: executor, tester, main agent.
- Dependencies: `M0-T02`, `M0-T03`.
- Verification gates: narrow-client unit tests, Framework tests, full unit suite, build, and lint.
- Blockers: exact schema fields must be checked against the pinned AWS SDK before implementation.
- Parallel boundaries: independent from phone-number lookup after provider registration changes are coordinated.

### M4-T05 — Document and verify lifecycle and lookups

- Status: Complete.
- Goal: publish examples and reproducible generated reference documentation for `M4`.
- Scope: examples, schema descriptions, generated docs, maintained architecture documentation, and fixture-free verification.
- Constraints: generated reference pages are not hand-edited; no credentials, personal identifiers, real fixtures, or real AWS calls.
- Acceptance criteria: all `M4` behavior is documented and two consecutive generations are clean.
- Roles: scribe, tester, main agent.
- Dependencies: `M4-T02`, `M4-T03`, `M4-T04`.
- Verification gates: format, full tests, focused race tests, build, lint, two generations, and diff audit.
- Blockers: none after implementation.
- Parallel boundaries: example authoring may begin from frozen schemas; generation is serialized after provider registration.

## M5 — Hours-of-operation overrides

Goal: manage an Amazon Connect hours-of-operation override as a standalone Terraform resource so removed attributes are reconciled explicitly.

Status: Complete.

### M5-T01 — Freeze the override contract

- Status: Complete.
- Goal: define the schema and conditional semantics for dates, type, configuration, and recurrence from current AWS API evidence.
- Scope: standalone identity, CRUD, import, absence behavior, ordering, and validation.
- Constraints: do not invent undocumented conditional rules or canonical ordering; do not copy AWSCC optional/computed removal behavior.
- Acceptance criteria: the contract identifies every mutable field, distinguishes omitted from empty values where the API does, and specifies an unambiguous `instance_id:hours_of_operation_id:override_id` import.
- Roles: architect, explorer, main agent.
- Dependencies: `M0`.
- Verification gates: current AWS API and pinned SDK type audit.
- Blockers: none. The API can explicitly clear `config` with an empty list but cannot explicitly clear `description` or recurrence. Removing either optional field therefore requires replacement; value changes remain mutable.
- Parallel boundaries: fake fixtures may be drafted after the contract is frozen.

### M5-T02 — Implement override CRUD and import

- Status: Complete.
- Goal: implement create, describe/read, update, delete, and import through a narrow Connect interface.
- Scope: resource schema, API mapping, registration, not-found handling, and complete planned-value updates.
- Constraints: no provider-local lock unless evidence shows shared mutable parent state; no real AWS calls.
- Acceptance criteria: removals are sent explicitly where supported, read removes absent state, delete tolerates absence, and import hydrates all identity fields.
- Roles: executor, main agent.
- Dependencies: `M5-T01`.
- Verification gates: focused unit and Framework tests.
- Blockers: none.
- Parallel boundaries: examples may proceed only after schema compilation.

### M5-T03 — Verify and document overrides

- Status: Complete.
- Goal: establish fixture-free lifecycle confidence and publish accurate documentation.
- Scope: boundary validation, mapping, update/removal, not-found, import, examples, generated docs, and maintained docs.
- Constraints: real AWS verification remains supplementary and separately authorized.
- Acceptance criteria: focused and full tests, build, lint, and two clean generations pass.
- Roles: tester, scribe, main agent.
- Dependencies: `M5-T02`.
- Verification gates: repository standard verification sequence.
- Blockers: none after implementation.
- Parallel boundaries: documentation and independent testing may proceed after the implementation checkpoint.

### M5-T04 — Improve time-window configuration

- Status: Complete.
- Goal: replace the API-shaped schedule input with concise Terraform time windows before publication.
- Scope: rename `config` to `time_windows`; replace nested hour/minute objects with validated `opens` and `closes` strings in `HH:MM` format; make the set optional with a canonical empty default.
- Constraints: `day` remains required and is never inferred; omission and an explicit empty set are equivalent; AWS create/update requests always receive a non-nil configuration slice; do not impose ordering or overlap rules not established by AWS.
- Acceptance criteria: `CLOSED` and `STANDARD` accept no windows and send `Config: []`; `OPEN` requires at least one window; removing the final window sends an explicit empty update; read maps an empty remote configuration to the canonical empty set; all time boundaries from `00:00` through `23:59` round-trip.
- Roles: executor, tester, scribe, main agent.
- Dependencies: `M5-T03`.
- Verification gates: schema implementation validation, mapping and lifecycle unit tests, focused race tests, full tests, build, lint, and two clean documentation generations.
- Blockers: none.
- Parallel boundaries: implementation owns the hours resource/test pair; examples and generated documentation follow the compiled schema.

## M6 — Connect data tables

Goal: manage data-table metadata, its complete provider-managed attribute set and explicit DEFAULT values together, plus non-default records with composite primary keys.

Status: Complete.

### M6-T01 — Freeze table ownership and schema

- Status: Complete.
- Goal: define authoritative ownership for table metadata, attributes, and explicit DEFAULT values.
- Scope: combined `awscontrib_connect_data_table` schema, lifecycle ordering, import, lock versions, and partial batch failures.
- Constraints: attributes are keyed by name for stable Terraform addressing; removal deletes the remote attribute; lock versions are computed operational tokens; no automatic rollback after partial success.
- Acceptance criteria: `attributes` and `default_values` have deterministic map semantics; omitted `PrimaryValues` creates a default value; defaults are identified by empty primary values, irrespective of record ID (corrected by M14-T02); absence from `default_values` means no stored default even if the console renders an implicit empty default row; import adopts the complete remote schema/default set.
- Roles: architect, explorer, main agent.
- Dependencies: `M0`.
- Verification gates: current AWS API and pinned SDK audit plus the owner's 2026-08-19 CLI observations recorded in the architecture log.
- Blockers: none for the initial schema. `status` exposes only the verified `PUBLISHED` value and is replacement-only; attribute validation remains deferred because its update/removal behavior is not representable reliably through the pinned SDK; initial tag deferral is superseded by M15. Changing an attribute from primary to non-primary requires table replacement because the SDK serializer cannot send `Primary:false`.
- Parallel boundaries: record implementation waits for this contract.

### M6-T02 — Implement table, attributes, and DEFAULT lifecycle

- Status: Complete.
- Goal: implement the combined table resource and explicit deletion of removed attributes and defaults.
- Scope: table CRUD, attribute create/update/delete, DEFAULT create/update/delete with `PrimaryValues` omitted, registration, import, and refresh.
- Constraints: primary attributes are created before dependent values; removed attributes are deleted last; every paginated read is exhausted; nonempty batch `Failed` results are errors even on HTTP 200.
- Acceptance criteria: create and update converge metadata/schema/defaults, read reconstructs authoritative state, delete tolerates absence, and partial completion remains recoverable by refresh and reapply.
- Roles: executor, main agent.
- Dependencies: `M6-T01`.
- Verification gates: narrow-client lifecycle tests, pagination tests, Framework tests, and build.
- Blockers: `M6-T01`.
- Parallel boundaries: shared table coordination may be implemented with this task; record work starts after its interface is stable.

### M6-T03 — Freeze non-default record ownership

- Status: Complete.
- Goal: define `awscontrib_connect_data_table_record` for nonempty, possibly composite primary keys.
- Scope: canonical primary-key map, authoritative non-primary value map, computed record ID, update/delete semantics, and import decision.
- Constraints: ordinary records may not use the DEFAULT sentinel; primary-value slices are sorted lexicographically by attribute name; removing a managed value deletes the remote cell; overlapping cell ownership is unsupported.
- Acceptance criteria: the full remote record value set is discovered during read so out-of-band values appear as drift; primary-key changes are replacement-only for the initial contract; the initial import decision is revisited by `M6-T06` after ownership reconstruction becomes verifiable.
- Roles: architect, explorer, main agent.
- Dependencies: `M6-T01`.
- Verification gates: current AWS API and pinned SDK type audit.
- Blockers: none. Read resolves the record ID from paginated primary values, then loads the complete remote record by that ID. The initial import omission was superseded by `M6-T06` after the record-ID lookup path established that both primary values and the complete authoritative value set can be reconstructed.
- Parallel boundaries: implementation follows the stable combined-table client/locking boundary.

### M6-T04 — Implement composite data-table records

- Status: Complete.
- Goal: implement non-default record create/read/update/delete with composite primary keys.
- Scope: canonical API conversion, authoritative value reconciliation, shared table-key coordination, computed record ID, and diagnostics for mixed batch results.
- Constraints: `primary_values` must be nonempty; `values` must be nonempty; no DEFAULT record ownership; no delimiter-based composite identity.
- Acceptance criteria: composite keys are stable regardless of Terraform map order, removed values are deleted explicitly, external values surface as drift, concurrent same-table mutations serialize within one provider process, and partial batch results are actionable.
- Roles: executor, tester, main agent.
- Dependencies: `M6-T02`, `M6-T03`.
- Verification gates: exhaustive mocked lifecycle, pagination, lock, batch-failure, unknown-value, and race tests.
- Blockers: preceding contracts.
- Parallel boundaries: documentation may proceed from the compiled schema; final verification is serialized.

### M6-T05 — Document and verify data tables

- Status: Complete.
- Goal: publish examples and complete fixture-free verification for both data-table resources.
- Scope: explicit defaults, composite keys, destructive attribute ownership warning, generated docs, maintained docs, and full verification.
- Constraints: no hand-edited generated pages and no claim of real-service acceptance coverage.
- Acceptance criteria: examples demonstrate DEFAULT and composite-record use; full tests, focused race tests, build, lint, and two clean generations pass.
- Roles: scribe, tester, main agent.
- Dependencies: `M6-T02`, `M6-T04`.
- Verification gates: repository standard verification sequence plus final diff audit.
- Blockers: none after implementation.
- Parallel boundaries: independent testing and maintained documentation may proceed after source completion.

### M6-T06 — Add non-default record import

- Status: Complete.
- Goal: permit safe adoption of existing non-default data-table records by stable AWS record ID.
- Scope: import `instance_id:data_table_id:record_id`, reconstruct the composite primary-value map and complete authoritative value map during refresh, document migration behavior, and reject absent, ambiguous, or `DEFAULT` identities.
- Constraints: import performs no mutation; imported state adopts every remote non-primary cell; identifiers are not encoded from delimiter-separated composite primary values; all reads paginate and detect repeated tokens.
- Acceptance criteria: import seeds stable identity, first refresh reconstructs `primary_values`, `values`, and `record_id`, missing records are removed from state, malformed identifiers produce actionable diagnostics, and the generated resource documentation includes an import example.
- Roles: executor, tester, scribe, main agent.
- Dependencies: `M6-T04`, `M6-T05`.
- Verification gates: focused import and pagination tests, full tests, focused race tests, build, lint, and two clean documentation generations.
- Blockers: none.
- Parallel boundaries: source and focused tests share one implementation boundary; documentation follows the compiled schema; independent verification begins after integration.

## M7 — Connect request-efficiency hardening

Goal: make normal Terraform concurrency safe for Amazon Connect's low per-operation API quotas without requiring provider-specific Terraform CLI settings.

Status: Complete.

### M7-T01 — Establish the operation scheduling contract

- Status: Complete.
- Goal: define one process-local scheduling boundary for every Amazon Connect request made by the provider.
- Scope: current operation inventory, documented rate and burst quotas, shared client ownership, cancellation, physical retry attempts, and cross-process limitations.
- Constraints: Amazon Connect quotas are account-and-Region-wide while Terraform may start independent provider processes for aliases or separate runs; do not claim global quota enforcement; do not add filesystem, daemon, or distributed coordination.
- Acceptance criteria: one provider process shares operation-specific pacing across every resource and data source; each physical AWS attempt is paced; at most two Connect requests are in flight; defaults are 2 requests per second per current operation with burst 1; waiting honors context cancellation.
- Roles: explorer, executor, main agent.
- Dependencies: `M4`, `M5`, `M6`.
- Verification gates: current AWS quota evidence, SDK middleware-stage verification, deterministic scheduler tests, and race tests.
- Blockers: none. The pinned SDK trace verified that Finalize middleware immediately after `Retry` executes once per physical attempt; a fairness correction moved operation pacing before global-slot acquisition so queued same-operation requests do not occupy both slots.
- Parallel boundaries: the connection/client boundary and scheduler tests are one ownership unit; service request reduction can be investigated independently.

### M7-T02 — Reduce requests across current Connect surfaces

- Status: Complete.
- Goal: eliminate unnecessary requests and reduce pagination without weakening state ownership or drift detection.
- Scope: all registered Connect resources and data sources; filtered data-table DEFAULT reads; narrow record filters; explicit page sizes; batch-limit and redundant-refresh audit.
- Constraints: preserve complete pagination, exact-match semantics, unrelated association preservation, authoritative table and record ownership, lock-version handling, and recoverable partial mutations.
- Acceptance criteria: record reads remain narrowly filtered; every paginator has a verified page-size decision; batch-capable mutations use documented limits; retained pre-reads and post-reads have correctness justification. The original table-refresh `DEFAULT` record filter is superseded by M14-T02 and M14-T03: table defaults are now batch-described by remote non-primary attribute name and empty primary values.
- Roles: explorer, executor, tester, main agent.
- Dependencies: `M7-T01` contract may proceed in parallel until integration.
- Verification gates: exact request-input and request-count tests for every changed surface, focused lifecycle tests, and full unit tests.
- Blockers: none. Request-count tests verify explicit page sizes and filters; unchanged table metadata and DEFAULT values avoid redundant mutations and lock-refresh reads.
- Parallel boundaries: service source and fake-client tests are one edit boundary distinct from `internal/conns`.

### M7-T03 — Verify and document request hardening

- Status: Complete.
- Goal: independently verify pacing, cancellation, retry-attempt accounting, request reduction, and preserved lifecycle behavior.
- Scope: focused concurrency and race tests, full repository gates, architecture documentation, durable decisions, and session handoff.
- Constraints: no real AWS calls; generated provider reference pages are not hand-edited; process-local behavior must not be described as account-wide enforcement.
- Acceptance criteria: focused and full tests, race tests, build, lint, two deterministic generations, and diff checks pass; documentation states the provider-process boundary and remaining collision cases.
- Roles: tester, scribe, main agent.
- Dependencies: `M7-T01`, `M7-T02`.
- Verification gates: repository standard fixture-free sequence plus independent request-count and concurrency audit.
- Blockers: none. Full tests, focused race tests, build, lint, two deterministic generations, and diff checks passed without real AWS calls.
- Parallel boundaries: independent verification begins after the source checkpoint; maintained documentation follows verified behavior.

## M8 — Resource name exposure

Goal: expose a useful name attribute from each resource where Amazon Connect provides a stable remote name.

Status: Complete.

### M8-T01 — Define the resource-name contract

- Status: Complete.
- Goal: determine the remote name, lookup operation, schema mode, and drift semantics for every registered resource.
- Scope: audit `awscontrib_connect_queue_quick_connect_associations`, `awscontrib_connect_hours_of_operation_override`, `awscontrib_connect_data_table`, and `awscontrib_connect_data_table_record`; preserve the existing `name` attributes on hours overrides and data tables.
- Constraints: `name` means the AWS remote object's name; do not expose Terraform configuration labels, parent-resource names, or synthetic values where the managed remote object has no intrinsic name; do not add an API lookup whose request cost is disproportionate to the diagnostic value without explicit approval.
- Acceptance criteria: each resource is classified as already named, remotely nameable through an existing response, remotely nameable only through an additional lookup, or not meaningfully nameable; the resulting schema and refresh behavior are explicit and testable.
- Roles: explorer, architect, main agent.
- Dependencies: `M7` so request-cost decisions use the completed scheduling and request inventory.
- Verification gates: current AWS API and pinned SDK audit plus Framework schema review.
- Blockers: none. The owner confirmed that `name` means the AWS remote name when applicable. Hours overrides and data tables already expose their remote names; association-edge and record resources have no intrinsic AWS resource name and must remain unnamed.
- Parallel boundaries: read-only contract investigation may begin after `M7` verification; implementation requires the contract decision.

### M8-T02 — Implement and verify resource names

- Status: Complete.
- Goal: implement the approved `M8-T01` name attributes and refresh mapping where any applicable name is missing.
- Scope: schemas, API mapping, drift behavior, tests, examples, generated reference documentation, and maintained documentation.
- Constraints: no synthetic data-source-style identity; no hand-edited generated reference pages; preserve import compatibility and avoid unnecessary AWS requests.
- Acceptance criteria: every resource classified as remotely nameable exposes the approved `name` attribute consistently after create, read, and import; unnamed resource kinds remain explicitly documented rather than populated with misleading values.
- Roles: executor, tester, scribe, main agent.
- Dependencies: `M8-T01`.
- Verification gates: focused schema and lifecycle tests, full tests, race tests where applicable, build, lint, and two deterministic generations.
- Blockers: none. The audit found no missing applicable attribute: hours overrides and data tables already expose AWS names, while association-edge and record resources have no intrinsic AWS name. No schema or API changes were required.
- Parallel boundaries: implementation ownership follows the affected resource/test pairs; documentation follows stable schemas.

## M9 — Stable data-table identity planning

Goal: prevent in-place data-table and record updates from producing false replacement plans for dependent records.

Status: Complete.

### M9-T01 — Preserve stable computed identities during updates

- Status: Complete.
- Goal: retain known data-table and record identities in plans when the corresponding remote object is not being replaced.
- Scope: computed data-table ID and ARN, computed record ID, and focused schema/plan-modifier tests.
- Constraints: creation must retain unknown computed identities; genuine replacement of a table identity or record primary key must remain replacement-only; do not change lifecycle ownership or AWS requests.
- Acceptance criteria: an in-place table update preserves its known ID and ARN in the plan; an in-place record update preserves its known record ID; a dependent record no longer sees its table ID become unknown solely because its parent receives an in-place update.
- Roles: executor, tester, main agent.
- Dependencies: `M6`.
- Verification gates: focused schema and plan-modifier tests, full unit tests, formatting, and lint.
- Blockers: none. Computed data-table ID/ARN and record ID now retain known prior state during updates while remaining unknown during creation. Executable tests preserve replacement for changed known `primary_values` and in-place behavior for ordinary `values`.
- Parallel boundaries: the table/record schemas and their focused tests form one implementation boundary; independent verification follows the implementation checkpoint.

## M10 — Dependabot release-age policy

Goal: avoid routine dependency-update pull requests for newly published package versions while preserving prompt security updates.

Status: Complete.

### M10-T01 — Require a seven-day version-update cooldown

- Status: Complete.
- Goal: require routine Dependabot updates to reference package releases that are at least seven days old.
- Scope: root Go module, tools Go module, and GitHub Actions update entries in `.github/dependabot.yml`.
- Constraints: apply the cooldown uniformly; retain existing schedules and groups; GitHub security updates remain exempt from cooldown behavior.
- Acceptance criteria: every configured ecosystem entry specifies `cooldown.default-days: 7`; the YAML parses successfully; no unrelated automation changes are introduced.
- Roles: executor, tester, main agent.
- Dependencies: none.
- Verification gates: YAML parsing, semantic configuration audit, and diff check.
- Blockers: none. All three update entries specify `cooldown.default-days: 7`; local YAML parsing and semantic comparison passed. GitHub's live Dependabot validator was not invoked.
- Parallel boundaries: configuration is one edit boundary; independent verification follows the implementation checkpoint.

## M11 — Intent-based hours-of-operation overrides

Goal: replace the API-shaped hours-of-operation override configuration with an intent-based singular-resource schema in the breaking `v0.5.0` release while preserving classifiable `v0.4.x` state.

Status: Proposed.

### M11-T01 — Freeze override intent semantics

- Status: In progress.
- Goal: define an ergonomic, mutually exclusive schema for temporary closures, temporary replacement hours, recurring closures, and recurring open hours.
- Scope: `temporary_closure`, `temporary_hours`, `recurring_closure`, and `recurring_hours`; inclusive effective dates; weekly, monthly, and yearly recurrence; full-day and partial-day behavior; time-range ordering; AWS request and response normalization.
- Constraints: one Terraform resource continues to own one AWS override; weekly recurrence requires an explicit weekday; `recurring_closure.hours` omission means a full-day closure encoded as `00:00`–`00:00`; do not infer unverified temporary, monthly, yearly, overlap, or midnight behavior; do not introduce a plural authoritative resource.
- Acceptance criteria: every supported intent has one unambiguous Terraform-to-AWS mapping; invalid combinations are enumerated; import/read classification is deterministic; equivalent absent and empty AWS recurrence selectors normalize without perpetual diffs.
- Roles: architect, explorer, main agent.
- Dependencies: `M5`.
- Verification gates: current AWS API documentation, pinned SDK audit, and owner-provided console payloads for every supported intent and recurrence shape.
- Blockers: temporary whole-day closure, temporary replacement hours, recurring partial closure, recurring open hours, and monthly/yearly payload mappings remain unverified. The owner-observed weekly full-day closure payload establishes `OverrideType: CLOSED`, an explicit weekday, `00:00`–`00:00`, `Frequency: WEEKLY`, and `Interval: 1`.
- Parallel boundaries: evidence collection may be divided by intent; the main agent owns the final public contract.

### M11-T02 — Define the `v0.4.x` state migration contract

- Status: Proposed.
- Goal: make the `v0.5.0` configuration break deliberate without making canonical existing state unreadable.
- Scope: resource schema versioning, prior schema, state upgrader, classifiable legacy combinations, diagnostics for unclassifiable states, and an operator migration procedure.
- Constraints: state upgrading cannot call AWS or rewrite practitioner configuration; preserve instance, parent, override identity, name, description, dates, recurrence, and time windows; never guess when a legacy combination has no intent-preserving representation.
- Acceptance criteria: canonical `STANDARD` temporary, recurring `CLOSED`, and recurring `OPEN` states upgrade deterministically; unsupported combinations fail with actionable instructions to remain on `v0.4.3`, normalize and refresh state, then upgrade; equivalent rewritten `v0.5.0` configuration plans no remote mutation.
- Roles: architect, executor, tester, main agent.
- Dependencies: `M11-T01`.
- Verification gates: Framework raw-state upgrade tests from the version-zero schema, semantic equivalence tests, and unsupported-state diagnostic tests.
- Blockers: the classifiable legacy matrix cannot be finalized until `M11-T01` freezes all intent mappings.
- Parallel boundaries: prior-state fixtures may be prepared after the intent model freezes; upgrader implementation and lifecycle integration share one ownership boundary.

### M11-T03 — Implement the breaking singular-resource schema

- Status: Proposed.
- Goal: implement the frozen intent schema and canonical AWS translation in the existing `awscontrib_connect_hours_of_operation_override` resource.
- Scope: schema, models, validation, planning, CRUD translation, refresh classification, import, state upgrade, narrow helpers, and focused tests.
- Constraints: remove the public `effective_from`, `effective_till`, `override_type`, `time_windows`, and `recurrence` configuration surface; retain the resource type, remote identity, and composite import identity; changes that require clearing recurrence replace the override; avoid speculative shared abstractions.
- Acceptance criteria: exactly one intent is required; all frozen shapes round-trip; unknown values defer validation correctly; canonical migrated state and equivalent configuration produce a stable plan; unclassifiable remote objects return precise diagnostics rather than being rewritten.
- Roles: executor, tester, main agent.
- Dependencies: `M11-T01`, `M11-T02`.
- Verification gates: schema and metadata tests, mapping tests, CRUD and import tests, state-upgrade tests, focused race tests, full tests, formatting, build, and lint.
- Blockers: implementation must not begin before the schema and migration contracts are approved.
- Parallel boundaries: the resource and its focused tests are one implementation boundary; independent verification begins after the implementation checkpoint.

### M11-T04 — Publish the `v0.5.0` migration surface

- Status: Proposed.
- Goal: document and verify the breaking change so operators can upgrade deliberately and detect unintended replacements before apply.
- Scope: examples, generated resource reference, maintained overview and structure documentation, changelog, `v0.4.x` to `v0.5.0` migration guide, and release-readiness verification.
- Constraints: generated reference documentation is produced by `make generate`; do not claim real-AWS verification without separately authorized execution; state migration does not rewrite `.tf` files.
- Acceptance criteria: each intent has an executable example; the migration guide includes refresh, configuration rewrite, provider constraint, initialization, and plan-review gates; breaking behavior and unclassifiable-state recovery are prominent; two consecutive generations are clean.
- Roles: scribe, tester, main agent.
- Dependencies: `M11-T03`.
- Verification gates: repository standard fixture-free sequence, migration fixture plans, two deterministic generations, diff audit, and release checklist review.
- Blockers: release authorization and any real-AWS validation remain separate owner decisions.
- Parallel boundaries: migration prose and examples may begin from the frozen schema; generated documentation and final verification follow compiled implementation.

## M12 — Amazon Connect data-table lookup

Goal: read one existing data table by ID or exact name without managing its lifecycle.

Status: Complete; fixture-free verified.

### M12-T01 — Add singular lookup and reference documentation

- Status: Complete.
- Goal: expose `awscontrib_connect_data_table` with a stable remote identity and metadata.
- Scope: exactly one of `data_table_id` or `name` with required `instance_id`; direct `DescribeDataTable` lookup by ID; paginated `SearchDataTables` lookup by exact name; provider registration, example, and generated reference.
- Constraints: require one exact match; reject missing, ambiguous, incomplete, and repeated-token results; do not read table attributes or values through this metadata lookup.
- Acceptance criteria: the data source returns ID, ARN, name, description, time zone, status, value lock level, and tags; both lookup modes are documented.
- Roles: main agent.
- Dependencies: `M6`.
- Verification gates: mocked lookup and Framework validation tests, full unit tests, focused race tests, Go build, lint, documentation generation, and diff review passed.
- Blockers: no real-AWS fixture is available.
- Parallel boundaries: one service file and provider registration form the implementation boundary.

## Deferred

- Actions, functions, and ephemeral resources remain out of scope unless a future milestone establishes a concrete use case.
- Shared retry, identifier, validator, and diagnostic packages are deferred until repeated implementations establish their contracts.
