# Session handoff

## 2026-12-22 — M21

- [x] Owner approved both IAM Identity Center application resources. Reviewed upstream PR #47267 and AWS API contracts.
- [x] M21-T01 grant lifecycle implemented. Independent review prompted exact-one enforcement at apply, identity checks on update and explicit handling of ambiguous unknown grant types. Added SDK retries for propagation conflicts. Grant and connection package lint passed.
- [x] M21-T02 IAM actor policy and M21-T03 authoritative application grants implemented. The owner requested both grant models with an ownership warning in each reference. Independent review covered empty lists, defaults and partial writes. Added import recovery guidance and normalization of repeated URI and audience strings.
- [x] Preview based on 4514981 includes existing local Connect pacing changes. macOS ARM64 SHA-256 `d052f4d24864c27c6c38a78e075d5189210b906858ba7eaa4973c5220a5615d7`. Use `TF_CLI_CONFIG_FILE=/private/tmp/awscontrib-grants.ixuAoi/terraform.rc` for this preview only. This supersedes the earlier two-resource preview.
- [x] Build, make lint, go vet ./..., terraform fmt -check -recursive examples, git diff --check, matching reference generations and offline terraform validate for all three example directories passed. Only the development override warning appeared. No tests or AWS calls.
- [ ] Owner to verify singular updates and type replacement, plural additions and removal by omission or false on a separate application, and equivalent policy formatting. Verify read-only imports. After acceptance update the seven-resource expectation in internal/provider/provider_test.go and add focused mocked lifecycle, partial failure, policy, retry and Framework checks.
- [ ] Obtain batch acceptance before automated tests. No live AWS access authorized.
- Preserve existing local Connect pacing and phone-book work.

## Updated

2026-12-14, Australia/Brisbane.

## v0.4.14 release candidate

The owner accepted M19 and M20 for release. Standard queue discovery and provider logging are based on v0.4.13. Connect pacing changes remain separate. Local verification passed the full fixture-free suite, race checks for all internal packages, build, lint, clean reference regeneration and offline Terraform validation. No live AWS checks. Verify the signed release and Registry installation after publication.

## Connect user adoption and destroy opt-in release

The owner accepted the combined M17-T03 and M17-T04 preview on 2026-12-06 and authorized v0.4.12. Preview SHA-256 `4f50150592fb6a34dd52393e65e32e128c4d0a47ee3a9809f0a2046e3f5fc12d`. Terraform 1.14 loopback runs verified adoption with omitted profiles and tags, an empty second plan, deletion using a saved opt-in, retention after revocation, and retention when upgrading state written by v0.4.11. No live AWS calls.

## Connect user and quick connect release

The owner accepted M17-T01 and M17-T02 and approved release on 2026-12-03. Accepted preview SHA-256 was `7e8f4a5080d4cbe942ac63bf9be2c13486551b225d3ddcffe32b04401bd20983`. The release checkout contains M17 from the working tree based on `09e2400`. The separate service pacing batch and the proposed hours-of-operation redesign are outside this release.

Fixture-free unit and focused race tests, lint, build, and two matching documentation generations passed. A Terraform 1.14.0 run against a loopback fixture verified create and adopt, reconciliation, an empty subsequent plan, and retention on destroy. Signed publication is handled by the tag-triggered release workflow.

## Directory Service Data membership batch

The owner confirmed M16-T01 works well and authorized release on 2026-12-01. Accepted preview SHA-256 was 3b00a95237b54fb53298084d51e8cbd1483c024c70b7c7e9c3111807d925d6ec, built from the working tree based on 58cd9f6. Release target is v0.4.10 via the tag-triggered GitHub Actions workflow. The resource reference includes comma-separated import examples and SID verification limits. No agent-run AWS calls. Preserve the unrelated untracked docs/agent-workspace-phone-book.md.

## Previous discovery batch

The owner accepted the four plural Connect data sources on 2026-11-28 and authorized v0.4.9. M2-T04 fixture-free tests cover all four Framework Read paths, pagination, error handling, type and tag filters, empty results, nullable fields and registration. Full unit tests, focused race checks, build, lint and reproducible reference generation passed. No live AWS verification. Release via the v0.4.9 tag and verify the GitHub artifacts and Terraform Registry listing.

## Previous review

- PR preparation on 2026-10-13: tagging implementation committed as `a6f11ae` and pushed to `feat/aws-style-tagging`. GitHub connector PR creation returned HTTP 403 `Resource not accessible by integration`; no PR was created. Prepared body: `/Volumes/Data/tmp/awscontrib-tagging-pr.md`. Next action: restore connector PR permissions or obtain an explicit exception to the owner's prohibition on `gh`, then open against `main`. Do not merge or release.

- M15-T01 implements the owner-approved AWS tagging contract locally: provider `default_tags`/`ignore_tags`, data-table `tags`/computed `tags_all`, merge and validation, authoritative drift/import mapping, and locked in-place tag reconciliation. Other resources and lookup data sources do not gain tagging ownership. Examples, generated references, overview, structure, and changelog are updated.
- Formatting, full `make test`, build, lint with zero issues using `GOLANGCI_LINT_CACHE=/Volumes/Data/cache/awscontrib-tagging-lint`, two identical documentation generations, whitespace checks, independent lifecycle review, and provider/connections/Connect race tests passed. Final review added explicit regression coverage for default removal with omitted tags and known empty `tags_all`, and corrected provider-default diagnostic attribution. No live AWS tests or account calls occurred. M15-T01 is complete locally; the owner requested a PR, prepared on `feat/aws-style-tagging` targeting `main`. No merge or release is authorized.
- Direct data-table `TagResource`/`UntagResource` support remains a live verification gap: CloudFormation documents mutable tags, but Connect's tagging/IAM resource lists omit data tables. Next operator verification: review this diff, then use an explicitly authorized fixture to exercise tag create/change/removal, default changes, drift, and import. Restricted IAM policies need tag and untag permissions.

- M14-T03 is complete locally and uncommitted on `fix/data-table-default-discovery`. Table refresh now batch-describes defaults for every remote non-primary attribute with explicit empty primary values, including attributes absent from configuration. Exact observed `Value not found.` means absence; other failures or malformed/incomplete replies abort. Remote locks and ordinary record-resource reads are preserved.
- Full tests, formatting, lint (zero issues), generation with no reference changes, independent focused verification, and an offline SDK serialization probe passed. Additional Read/API-error regression preserves prior defaults and original cause. No agent-run AWS calls were made; corrected provider live behavior remains unverified. Table refresh requires `connect:BatchDescribeDataTableValue` permission. Next actions: review/commit/push the targeted-read changes, then verify normal plan against existing defaults using that build. Missing-item string matching remains an observed-contract limitation.

- M14-T02 is committed and pushed as `25cae94` on the same branch. It removed the DEFAULT record-ID assumption after repeated apply attempted duplicate default creation. Owner-run CLI showed the stored default has a UUID record ID and null primary values. Its full value scan is superseded by the uncommitted M14-T03 targeted reader; record resource filters remain unchanged.
- Regressions failed before the fix and passed after. Full tests, independent focused testing, formatting, lint (zero issues), generation without reference changes, and whitespace checks passed. No agent-run AWS calls were made. Next actions: review/commit/release the follow-up patch, then run a normal plan against the existing table using that provider build. Expected result: no proposed default addition. Live verification of the corrected provider remains pending.

- M14-T01 was merged in PR #34 (local merge commit `9d68531`). Create/Update planned-default retention remains, but its record-ID assumptions were incomplete and are superseded by M14-T02.

- Follow-up M13-T01 is complete: the owner approved optional `override_type`. Implemented optional/computed schema, enum omission, returned-type/null normalization, and stored-type retention after configuration removal. Created identity is recorded before type readback for recovery on errors.
- Full unit tests, focused independent tests, formatting, lint (zero issues with writable cache), and two deterministic generated-document runs passed. Real AWS remains unverified. The owner requested a PR; changes are prepared for branch `fix/optional-hours-override-type` targeting `main`. No release or merge was requested.
- Only `override_type` was changed. Nested time-window fields and data-table attributes retain their existing schemas; the M11 redesign remains pending.

- Completed a documentation/source review of API optionality across registered Connect schemas. Implementation remains unchanged; no tests or AWS calls were needed for this review.
- Confirmed mismatch: required `override_type` versus optional AWS create/update `OverrideType`. Any fix must cover request extraction and refresh normalization as well as schema flags; the omitted-type default remains unverified.
- Conditional candidates: optional nested override day/start/end fields require omission semantics; optional data-table `attributes` could default to an empty map while retaining authoritative ownership.
- AWS still marks table value lock level and recurrence frequency/interval required. Do not infer optionality from update operations or response models.
- The review initially made no code changes; the subsequently approved M13-T01 implementation is described above. The existing M11 contract/evidence work remains pending.

## Objective and outcome

Milestones `M9` and `M10` are implemented and fixture-free verified. Milestone `M11` targets a breaking `v0.5.0` redesign of the singular hours-of-operation override resource around four explicit practitioner intents, with state upgrading for classifiable `v0.4.x` states. Contract task `M11-T01` is in progress; implementation remains blocked on the remaining AWS payload evidence and contract approval.

`M12-T01` adds a singular Amazon Connect data-table lookup by ID or exact name. The source, registration, example, generated reference, and mocked/Framework verification are complete. `v0.4.4` is published on GitHub and indexed by Terraform Registry. Real-AWS behavior has not been verified.

## Registered public surfaces

Resources:

- `awscontrib_connect_queue_quick_connect_associations`
- `awscontrib_connect_hours_of_operation_override`
- `awscontrib_connect_data_table`
- `awscontrib_connect_data_table_record`

Data sources:

- `awscontrib_connect_phone_number`
- `awscontrib_connect_contact_flow_module`
- `awscontrib_connect_data_table`

## Completed work

- Added data-table ID lookup through `DescribeDataTable` and name lookup through paginated `SearchDataTables`, exact local matching, and a final describe call. Registered the new source and generated its reference page. Mocked/Framework tests, full unit and focused race suites, `go build ./...`, lint, `make generate`, and diff checks passed.
- Added a seven-day routine-version cooldown to Dependabot's root Go module, tools Go module, and GitHub Actions entries. Security updates remain exempt under GitHub's documented behavior.
- Added stable plan behavior for computed data-table `id`/`arn` and record `record_id` using Terraform Plugin Framework `UseStateForUnknown` modifiers.
- Added executable tests proving identities remain known during update and unknown during creation, changed known `primary_values` still replace records, and ordinary `values` remain mutable in place.

- Reused one Amazon Connect SDK client per configured provider process and added operation-specific pacing at 2 requests per second with burst 1, applied to every physical SDK attempt including retries.
- Limited one provider process to two in-flight Connect attempts. Pacing precedes slot acquisition so queued requests for one API do not starve independent operations; cancellation releases waiters without background goroutines.
- Set explicit page sizes across current Connect paginators, filtered table DEFAULT reads at the API using `RecordIds: ["DEFAULT"]`, retained record-ID filters, and added repeated-token protection to queue pagination.
- Avoided unchanged table metadata mutations and unnecessary intermediate DEFAULT lock refreshes while retaining authoritative final refresh and changed-default lock handling.

- Made `quick_connect_ids` mutable in place. Update removes previously owned IDs absent from the plan, then adds missing planned IDs under the queue-scoped coordinator. Requests remain batched at 50 and unrelated associations are preserved.
- Added exact phone-number lookup through fully paginated `ListPhoneNumbersV2`, a conservative 11-character server prefix, and full-number client-side equality.
- Added exact contact-flow-module lookup through paginated `SearchContactFlowModules` and client-side exact name matching.
- Added standalone hours-of-operation override CRUD/import. Optional `time_windows` use required day and `HH:MM` opening/closing strings; omission is a canonical empty set for full-day `STANDARD` or `CLOSED` overrides. Description and recurrence removal replace the override because AWS cannot clear those fields in place.
- Added a combined data-table resource owning table metadata, the complete set of attributes represented by its schema, and explicit DEFAULT values created with `PrimaryValues` omitted.
- Added an authoritative non-default record resource with canonical composite primary maps, complete remote-cell drift discovery, current value locks, and import by stable record ID.
- Added `instance_id:data_table_id:record_id` import for non-default records. First refresh reconstructs the complete primary-value and authoritative value maps without mutation; `DEFAULT`, malformed identities, duplicate responses, and repeated tokens are rejected.
- Registered table and record constructors through one shared `{instance_id, data_table_id}` coordinator factory.
- Added examples and generated reference documentation for all new surfaces; README and changelog link/catalog entries are updated.

## Deliberate limitations

- No real AWS fixture or acceptance result exists. All current evidence is mocked, Framework, race, build, lint, and generation verification.
- Table tags are represented by M15. Direct mutation is fixture-free verified but live service behavior remains unverified. Attribute validation rules remain deferred because multiple false/zero removals cannot be serialized reliably by the pinned SDK.
- Data-table status accepts only `PUBLISHED`; `SAVED` remains contradictory in AWS prose versus the pinned SDK enum and official valid-values section.
- Changing a table attribute from primary to non-primary replaces the table because the SDK cannot serialize `Primary:false`. Attribute map-key renames are delete/create and can remove values.
- Record import adopts every remote non-primary cell. Configuration must include every value that should be preserved because a later authoritative plan may delete omitted cells.
- Queue/table coordinators are provider-process-local; they do not serialize separate Terraform processes or states.
- Connect scheduling is also provider-process-local. Aliased provider configurations in independent processes, concurrent Terraform runs, other AWS clients, and account-specific lower quotas can still collide with the account-and-Region service quota.

## Verification state

For `M10-T01`, local YAML parsing, exact-entry semantic checks, independent configuration review, and diff checks passed. GitHub's live Dependabot validator was not invoked.

For `M9-T01`, focused modifier tests, the full unit suite, independent Connect race tests, formatting, lint, and diff checks passed. Lint required a writable cache under `/private/tmp`; it reported zero issues and exited successfully. No AWS calls were made.

Parent verification passed:

- `make test` with Connect coverage 81.4%, connections coverage 87.3%, and provider coverage 95.7%;
- full ordinary and race tests independently, plus focused import verification;
- `go build ./...`;
- `make lint` with zero issues;
- two consecutive `make generate` runs using pinned Terraform CLI 1.14.0;
- `git diff --check` and example formatting.

Independent verification passed all feature-level tests and race checks. Its default-cache lint/generation attempts were environment-limited; parent escalated runs completed the genuine gates. No AWS calls were made.

## Working tree and next actions

- `M12-T01` is fixture-free verified. No real AWS call has been made; any future acceptance coverage requires authorized fixtures.
- `M11-T01` is in progress. Collect and verify payloads for temporary whole-day closure, temporary replacement hours, recurring partial closure, recurring open hours, and supported monthly/yearly recurrence shapes; then freeze the contract before implementation.
- Preserve one Terraform resource per AWS override. Do not introduce the rejected authoritative plural resource; AWS has no batch override mutation API and collection applies would be non-atomic.
- Design the `v0.4.x` schema-zero state upgrader only after intent mappings are frozen. It must not call AWS or guess at unclassifiable legacy combinations.
- The owner authorized and completed the `v0.4.4` release, including the completed M10 Dependabot cooldown. Release commit: `3cae353acaf65a6dc4ea6104e7181bc331b2d1c2`.
- `internal/service/connect/handler.js` is an unrelated owner file. It was never read or modified and must not be staged without explicit owner direction.
- `data_tables_awscontrib.tf` is a parallel conversion of the owner-supplied, untracked `data_tables.tf`; the source file was not modified. `docs/runbooks/migrate-data-tables-to-awscontrib.md` describes the migration gates and rollback.
- Record import is now implemented, removing the provider-side migration blocker. The migration remains an operator-controlled state transition: discover each stable record ID, import every table and record, and approve all targeted plans before removing any old AWSCC state address.
- GitHub tag tests and the signed release workflow succeeded; GitHub release assets include checksums and a detached signature. Terraform Registry listed `0.4.4` on 2026-09-24.
- M2 discovery implementation and fixture-free verification are complete.
- `M8` resource-name exposure is complete without source changes. Hours overrides and data tables already expose AWS names; association edges and records have no intrinsic AWS resource names and remain unnamed.
