# Durable project log

## 2026-12-22 — M21-T03 grant ownership

The owner chose to retain the singular resource and add a plural alternative with warnings on both. Choose one model per application across workspaces. Plural import takes only the application ARN. An omitted grant or false switch disables that grant. An empty set stays managed. Reconciliation reads all pages, checks for unplanned changes, puts changes before deletions and records acknowledged progress on partial failure. The APIs do not provide an atomic multi-grant write. Check AWS and import if a first write failed without state but succeeded remotely.

## 2026-12-22 — M21 IAM Identity Center application settings

The owner approved two standalone resources. [Upstream PR #47267](https://github.com/hashicorp/terraform-provider-aws/pull/47267) closed without merging. The grant key combines the application ARN and [AWS grant type](https://docs.aws.amazon.com/singlesignon/latest/APIReference/API_Grant.html). Infer the type from one configured attribute. Require it to be unambiguous before planning an update. Settings are unordered and each issuer has one audience set. The authentication method is IAM only.

Both Put operations can overwrite existing settings. Check Get on create and require import for existing configurations. Concurrent writers can still race the check. Use the SDK retry budget for [propagation conflicts](https://docs.aws.amazon.com/singlesignon/latest/APIReference/API_PutApplicationGrant.html). Import uses the application ARN plus a comma and the full AWS type for grants, or only the ARN for IAM. Destroy removes imported settings as well.

## 2026-12-14 — Provider logging

The owner approved M20 across both services and requested a caller such as `groupMemberResource.Create`. Attach the receiver and method to the Framework context with tflog so the outer action survives SDK middleware calls. Separate attempt failures from Terraform failures. Record each signed attempt and use final diagnostics for action outcomes. Log only safe metadata, never raw requests, responses, errors, diagnostics or customer values. See [logging levels](../docs/overview.md#provider-logging).

Offline validation displayed `caller` and Terraform's separate `@caller` location with `TF_LOG_PROVIDER=DEBUG`. The provider-specific switch alone did not display these events in this CLI run.

## 2026-12-14 — Standard queue discovery

The owner narrowed M19-T01 to standard queues. Omit the proposed `queue_types` input and keep the computed `queue_type` field. Explicitly select STANDARD in both [ListQueues](https://docs.aws.amazon.com/connect/latest/APIReference/API_ListQueues.html) and [QueueSearchCriteria](https://docs.aws.amazon.com/connect/latest/APIReference/API_QueueSearchCriteria.html). An unfiltered ListQueues request would also return agent queues.

## 2026-12-05 — Opt-in destroy of adopted Connect objects

Keep adoption provenance separate from deletion policy. `destroy_adopted` is a persisted per-resource opt-in for users and quick connects. The default retains adopted and imported objects. A successful apply must record the opt-in before Terraform deletes the resource during destroy, removal, or replacement.

## 2026-12-05 — Minimal user adoption

Keep instance ID and username as the lookup key. Omitted routing and security profile settings are read from the matched user; the provider validates both requirements on the branch that provisions a missing user. Use the persisted adoption marker to retain omitted tags even after the opt-in flag is removed. For adopted or imported users, a configured tag map enables default-tag reconciliation.

## 2026-12-03 — Connect create or adopt

- Approved explicit `adopt_existing` on `awscontrib_connect_user` and `awscontrib_connect_quick_connect`. Match an exact username or name within the instance on first apply and use the AWS ID thereafter. Retain adopted and imported objects on destroy. Newly created objects follow the normal destroy lifecycle.
- Approval covers local implementation, examples, and static verification. Operator acceptance precedes automated tests.
- Same-name `create_before_destroy` can bind the old AWS ID to the replacement and then delete it during destruction of the old resource. The documentation calls for default replacement ordering with adoption enabled. For users, legacy phone configuration rejects changes that would overwrite distinct channel-specific after-contact-work settings.

Only the main agent edits this file. Record verified decisions, rejected approaches, and reusable lessons. Do not record credentials, account identifiers, or personal information.


Only the main agent edits this file. Record verified decisions, rejected approaches, and reusable lessons. Do not record credentials, account identifiers, or personal information.

## 2026-12-01 — Directory Service Data grant identity

The owner confirmed the preview works well and authorized the v0.4.10 release on 2026-12-01. The specific live scenarios exercised were not reported.

One resource owns one direct grant. Import uses directory_id,group_name,member_name[,member_realm] and reads both SIDs. The AWS write APIs address principals by name. Refresh and destroy check the recorded identifiers. After a confirmed removal clears state, a later creation resolves names anew. Changes between the final check and the write are also outside the SID guard. Treat ambiguous directory errors and unverifiable absent principals as diagnostics.

## 2026-10-13 — Approved AWS tagging conventions

- The owner requested a PR. Implementation commit `a6f11ae` was pushed on `feat/aws-style-tagging`; GitHub connector PR creation returned HTTP 403 `Resource not accessible by integration`. No PR, merge, or release resulted. The owner prohibits `gh`; fallback requires an explicit exception or repaired connector permissions.

- The owner approved provider `default_tags` and `ignore_tags` blocks plus resource `tags` and computed `tags_all`, with resource values overriding defaults and authoritative reconciliation of non-ignored user tags. Initial scope is the data-table resource; association edges, records, and hours overrides do not tag their parents.
- Preserve explicit tags matching defaults across refresh; import must discover remote tags without mutations and subsequent planning must compare them against configuration. New unknown provider tagging values are rejected before AWS client loading; resource unknown values defer planning.
- CloudFormation documents data-table `Tags` updates without interruption, while the Connect tagging support and IAM resource lists omit data tables. Direct tag mutation implementation and mocked checks must not be presented as live AWS evidence. No AWS calls are authorized by this task.
- Primary references: https://github.com/hashicorp/terraform-provider-aws/blob/main/docs/resource-tagging.md ; https://raw.githubusercontent.com/hashicorp/terraform-provider-aws/main/internal/tags/framework.go ; https://docs.aws.amazon.com/AWSCloudFormation/latest/TemplateReference/aws-resource-connect-datatable.html ; https://docs.aws.amazon.com/connect/latest/APIReference/API_TagResource.html ; https://docs.aws.amazon.com/connect/latest/APIReference/API_UntagResource.html
- Implemented explicit provider blocks and a copied connection configuration, optional resource `tags`, computed `tags_all`, and ARN-based untag-then-tag reconciliation under the existing table lock. Reads use `DescribeDataTable.Tags`, avoiding another tag listing request. Successful applies preserve configured null/empty tags; ordinary refresh remains authoritative. Empty-string tag values require map-presence checks, covered by regressions.
- Formatting, full unit/Framework tests, build, lint with zero issues using a writable cache, two identical generated-reference runs, independent lifecycle review, provider/connections/Connect race suites, and whitespace checks passed. The first lint attempt encountered default-cache write restrictions and a transient missing test import; the stable rerun passed. No dependencies or record/association/hour lifecycle changes were introduced. Final review added default-removal coverage proving omitted `tags` stays null and `tags_all` becomes known empty; invalid defaults now identify provider configuration rather than resource tags. M15-T01 is complete locally and remains uncommitted and unreleased.

## 2026-10-09 — Data-table DEFAULT state consistency

- M14-T03 is complete locally. Owner-run BatchDescribeDataTableValue with explicit empty PrimaryValues retrieves an existing default. Another owner-run command for an existing non-primary attribute without a default returned empty Successful and Failed Message `Value not found.`.
- Approved targeted approach: query every remote non-primary attribute, preserve returned lock versions, interpret only the observed missing-value message as absence, and fail on other per-item failures. AWS documents a Message field but no structured per-item failure code: https://docs.aws.amazon.com/connect/latest/APIReference/API_BatchDescribeDataTableValueFailureResult.html
- Implemented through the pinned SDK without dependency or schema changes. Complete remote attribute discovery feeds one sorted batch with explicit empty primary-value slices; zero non-primary attributes skips the batch. Unexpected, duplicate, incomplete, or unusable replies abort refresh. Record-resource reads are unchanged.
- Targeted tests failed before implementation and passed after. Full tests, formatting, lint (zero issues), generation with no reference diff, independent focused verification, and offline SDK serialization validation passed. API-error regression preserves prior defaults and original diagnostic cause. No agent-run AWS calls were made.
- Table refresh now requires `connect:BatchDescribeDataTableValue` permission; limited IAM policies must allow this action. The per-request batch limit is undocumented in reviewed AWS API/SDK sources; no invented maximum is introduced. Exact missing-item message semantics remain an observed-contract limitation.

- Follow-up M14-T02 is complete locally with owner approval. The owner reported successful replacement followed by another apply failing with an existing-value error. The prior change did not resolve persistent default discovery. An owner-run CLI lookup returned the expected default with a UUID record ID and null primary values, directly confirming that the prior response gate discarded it.
- Implemented correction: remove table-value record-ID filtering and classify defaults by empty primary values, irrespective of record ID. Pagination/classification regression failed before the fix, then passed; full tests, independent focused tests, formatting, lint (zero issues), generation with no reference diff, and whitespace checks passed. No agent-run AWS calls were made; corrected provider live behavior remains unverified.
- Supersedes the earlier fixed `DEFAULT` identity and request-filter assumptions. Table reads must paginate all values; ordinary record reads retain their actual record-ID filters. Expected tradeoff: more value pages for tables containing many ordinary records.

- The owner reported a clean Create returning null DEFAULT values despite successful remote creation, followed by plan proposing defaults already visible in saved state.
- Mocked Create and Update regressions reproduced the map-to-null failure before the fix. Successful apply now retains the exact planned DEFAULT map after the final remote refresh, including empty-map versus null semantics. Ordinary Read remains authoritative.
- DEFAULT-filtered list responses now accept omitted record IDs when primary values are empty, while excluding explicit non-default IDs and nonempty primary values. AWS documents `RecordId` as optional: https://docs.aws.amazon.com/connect/latest/APIReference/API_DataTableValueSummary.html
- The exact production response was not captured. Omitted record IDs and immediate read omissions are covered failure cases, not a verified diagnosis of the live AWS response.
- Full unit tests, formatting, lint (zero issues with writable cache), clean generated references, and independent focused verification passed. Changes are local and unreleased; no real AWS test was run.

## 2026-10-06 — API optionality review

- Follow-up M13-T01: the owner authorized making `override_type` optional. Implemented optional/computed schema with `UseStateForUnknown`, SDK enum omission for unconfigured creation, type readback after creation, and null normalization for absent API types. Explicit enum validation remains; removing configuration retains the stored type.
- Before type readback, Create stores the created identity and a null type so failed Describe calls leave recoverable state. Update resolves an unknown type after mutation; existing known types avoid additional readback calls.
- Added mocked omission/readback/failure tests plus removal and Framework planning tests. Full unit tests, focused independent verification, formatting, lint with zero issues, whitespace checks, and two deterministic generated-document runs passed. No real AWS calls were made. Generated reference, overview, changelog, roadmap, and handoff were updated.

- Compared current Connect schemas and request/state mapping with AWS API documentation. No implementation changes or real AWS calls were made.
- `override_type` is required in Terraform and request extraction but optional in AWS create/update. The reviewed documentation does not establish the omitted-type default; do not assume `STANDARD` without evidence. Reference: https://docs.aws.amazon.com/connect/latest/APIReference/API_CreateHoursOfOperationOverride.html
- Nested override `Day`, `StartTime`, and `EndTime` are optional in the API model but required by Terraform time windows. Their omission semantics remain unverified. Reference: https://docs.aws.amazon.com/connect/latest/APIReference/API_HoursOfOperationOverrideConfig.html
- Data-table `attributes` requires an explicit map even though AWS permits empty tables; the implementation accepts an empty map. Making omission canonical empty must preserve authoritative deletion semantics. Reference: https://docs.aws.amazon.com/connect/latest/APIReference/API_CreateDataTable.html
- AWS marks data-table `ValueLockLevel` required despite prose describing a default of `NONE`; recurrence `Frequency` and `Interval` are required. These are not confirmed optional-field mismatches.

## 2026-09-24 — Singular Amazon Connect data-table lookup

- The repository had a data-table resource but no registered data-table data source. The AWS Cloud Control provider changelog records an `awscc_connect_data_table` data source, so the new awscontrib lookup specifically adds exact name discovery and a direct Connect API path.
- Registered `awscontrib_connect_data_table` with required `instance_id` and exactly one of `data_table_id` or `name`. ID lookup uses `DescribeDataTable`; name lookup uses paginated `SearchDataTables`, exact local name matching, and a final describe call for a consistent metadata shape.
- The lookup exposes ID, ARN, remote name, description, time zone, status, value lock level, and tags. It does not read attributes or values or participate in mutation coordinators.
- Mocked/Framework lookup tests, full unit tests, focused race tests, `go build ./...`, `golangci-lint run` with a writable cache, `make generate`, and `git diff --check` completed without errors. Real-AWS behavior remains unverified.
- Release commit `3cae353acaf65a6dc4ea6104e7181bc331b2d1c2` and lightweight tag `v0.4.4` were pushed. GitHub's tag test and release workflows succeeded; the public release includes platform archives, manifest, checksums, and detached checksum signature. Terraform Registry's versions API listed `0.4.4` on 2026-09-24.
- References: https://docs.aws.amazon.com/connect/latest/APIReference/API_DescribeDataTable.html ; https://docs.aws.amazon.com/connect/latest/APIReference/API_SearchDataTables.html ; https://github.com/hashicorp/terraform-provider-awscc/blob/main/CHANGELOG.md

## 2026-08-18 — Initial repository research

### Verified repository state

- At the start of the session, the repository was a fresh `terraform-provider-scaffolding-framework` instance.
- At the start of the session, provider identity, module paths, examples, tests, and generated documentation still used `scaffolding`; this was resolved by the implementation recorded below.
- Provider configuration injects `*http.Client`; no AWS SDK dependency or AWS configuration exists.
- Registries for resources, data sources, actions, functions, and ephemeral resources are explicit methods on the provider.
- Documentation is generated by `tfplugindocs` from schemas and examples through `make generate`.
- CI builds, lints, checks generation, and runs acceptance tests with Terraform 1.13 and 1.14.
- At the start of the session, `README.md` said Go 1.24 or newer while both Go modules declared Go 1.25.8; the implementation resolved this at Go 1.26.

### Decisions

- Plan a small, service-oriented modular monolith with `internal/provider`, `internal/conns`, and `internal/service/<aws-service>` boundaries.
- Use `terraform-provider-aws` as the primary precedent for AWS SDK v2 integration and service ownership.
- Use `terraform-provider-awscc` only as a secondary Plugin Framework precedent; do not adopt Cloud Control generation.
- Start with explicit registration and narrow service client interfaces.
- Defer shared helper packages until at least two consumers demonstrate a stable abstraction.
- The first planned capability is a plural Amazon Connect quick-connect data source backed by `ListQuickConnects`.
- The quick-connect data source must exhaust API pagination unless its approved Terraform contract explicitly exposes pagination.
- A queue/quick-connect association resource was initially removed, then restored as milestone `M1` on 2026-08-18 after analysis showed it avoids data-source-driven two-apply convergence.
- Quick-connect discovery remains milestone `M2`.

### Owner decisions canonicalized on 2026-08-18

- Publish as `registry.terraform.io/hans-m-song/awscontrib`, matching repository owner `hans-m-song` and repository name `terraform-provider-awscontrib`.
- Use Terraform type name `awscontrib` and Go module `github.com/hans-m-song/terraform-provider-awscontrib`.
- Target Terraform CLI 1.0+ because protocol 6 supports it and the initial data source needs no newer feature.
- Target Go 1.26, aligned with the current upstream AWS provider; pin a consistent patch version during bootstrap.
- Match upstream AWS provider behavior where proportionate and import its reusable AWS configuration library if a spike validates the beta dependency. The fallback is direct AWS SDK for Go v2 configuration.
- Minimum AWS authentication scope is standard shared INI configuration/credentials support plus explicit profile selection.
- Represent plural quick-connect results as a predictably ordered list sorted by quick-connect ID.
- Require item `id`; expose other `ListQuickConnects` summary attributes when practical.
- Use only `ListQuickConnects` initially. Support API-exposed quick-connect-type filters and exact client-side name filtering after complete pagination.
- No stable real-AWS fixtures will be provided. Repeatable mocked and Framework tests are the required gate; any real-AWS smoke test is supplementary and separately authorized.
- Choose the most well-supported maintained AWS configuration integration at implementation time. Prefer stable AWS SDK for Go v2 APIs; use a HashiCorp helper only if its current support evidence is stronger.
- Follow current Terraform conventions for remaining schema choices: required string `instance_id`, optional string `name`, optional enum-validated set `quick_connect_types`, and computed list nested attribute `quick_connects` sorted by item ID.
- Omit a synthetic data-source-level `id` because the query has no remote identity and current Framework testing does not require one. Require the real AWS `id` within every returned quick-connect item.
- Expose all summary fields returned by `ListQuickConnects` as computed attributes: ID, ARN, name, type, last-modified region, and last-modified time.
- Model one queue/quick-connect association edge per Terraform resource. Serialize mutations per `{instance_id, queue_id}` within the provider process, reconcile through paginated membership reads, and document that cross-process concurrency is not guaranteed by AWS.

### Corrections and lessons

- Amazon Connect documents queue/quick-connect associations, not routing-profile/quick-connect associations. Routing profiles expose queues to agents; queues hold quick-connect associations.
- `ListQuickConnects` returns summaries. Full description and nested configuration require `DescribeQuickConnect`; adding per-item describe calls would materially change performance, permissions, throttling, and schema and therefore requires an explicit decision.
- `ListQuickConnects` does not expose a name parameter. Name filtering must be client-side if the implementation remains list-only; `SearchQuickConnects` is a distinct API and contract.
- Terraform lists preserve order, sets represent unordered unique values, and new Framework schemas should prefer nested attributes to blocks. These semantics drive the selected result and filter types.
- The existing HashiCorp AWS provider already exposes a singular `aws_connect_quick_connect` data source. The planned contribution is plural discovery rather than another singular lookup.

### Rejected approaches

- Copying the full `terraform-provider-aws` helper, generator, and SDKv2/Framework mux architecture: disproportionate to the repository's intended size.
- Using the AWS Cloud Control provider's generated-resource model: the initial capability uses a direct Amazon Connect list API.
- Encoding an incorrectly named routing-profile/quick-connect association resource.

### Primary references

- https://developer.hashicorp.com/terraform/plugin/framework
- https://developer.hashicorp.com/terraform/plugin/framework/data-sources
- https://developer.hashicorp.com/terraform/plugin/framework/data-sources/configure
- https://developer.hashicorp.com/terraform/plugin/framework/acctests
- https://docs.aws.amazon.com/connect/latest/APIReference/API_ListQuickConnects.html
- https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/connect_quick_connect
- https://github.com/hashicorp/terraform-provider-aws
- https://github.com/hashicorp/terraform-provider-awscc

## 2026-08-18 — Provider bootstrap and association resource

### Implemented

- Renamed the module to `github.com/hans-m-song/terraform-provider-awscontrib`, provider type to `awscontrib`, and server address to `registry.terraform.io/hans-m-song/awscontrib`.
- Set both Go modules to Go 1.26 and retained Terraform protocol 6 compatibility with Terraform 1.0+.
- Selected direct, stable AWS SDK for Go v2 configuration rather than the beta HashiCorp wrapper. Standard shared configuration/credentials behavior, optional `profile`, and optional `region` are supported.
- Added `internal/conns` for AWS configuration and client construction.
- Added `awscontrib_connect_queue_quick_connect_association` under `internal/service/connect`.
- Removed accidental scaffold resources, data sources, actions, functions, ephemeral resources, examples, and generated reference pages.
- Replaced template documentation, examples, catalog metadata, and generator naming with `awscontrib` content.
- Removed IBM-specific Copywrite automation so new project files are not assigned an incorrect copyright holder. Existing template notices remain where inherited.

### Association lifecycle

- One Terraform resource owns one `{instance_id, queue_id, quick_connect_id}` edge.
- All identity attributes are required and replacement-only.
- Create performs a membership pre-read, calls `AssociateQueueQuickConnects` when absent, and reconciles membership.
- Read exhausts `ListQueueQuickConnects` pagination and removes state when membership or the parent queue/instance is absent.
- Delete performs a membership pre-read, calls `DisassociateQueueQuickConnects` when present, tolerates concurrent not-found, and reconciles absence.
- Import format is `instance_id,queue_id,quick_connect_id`.
- Mutations serialize by `{instance_id, queue_id}` through a coordinator shared by resources created from one provider instance. Independent queues remain parallel.
- Reconciliation makes five observations with cancellation-aware waits of 250, 500, 750, and 1000 milliseconds. Only membership mismatch, typed internal-service errors, and throttling errors retry.

### Verified

- Focused race tests cover concurrency, reconciliation, not-found, pagination, import parsing, and transient/permanent errors.
- Provider tests cover profile/region mapping, configured data propagation, registration, and loader diagnostics.
- `go test ./...`, `go build ./...`, `make lint`, and two documentation generations passed.
- No real AWS calls were made because no stable fixture exists.

### Residual risks

- Queue locking is process-local. Multiple Terraform processes or states must not own the same association edge.
- AWS does not document concurrent-mutation isolation for these APIs.
- The 2.5-second reconciliation window is evidence-free until exercised against real Amazon Connect behavior and may require future tuning.

## 2026-08-18 — Initial release readiness

### Verified decisions

- Retained the scaffold's MPL-2.0 license, HashiCorp license notice, and IBM file headers. Upstream currently carries the same notices, and MPL-2.0 section 3.4 requires preservation of substantive license notices unless correcting a known factual inaccuracy.
- Replaced the scaffold CODEOWNERS entry with `@hans-m-song` and removed repository automation and community-policy text that claimed HashiCorp management of this repository.
- Replaced the inherited compliance-specific pull-request template with project-neutral verification and release-note prompts.
- CI now runs fixture-free unit and focused race tests without `TF_ACC` or acceptance-test naming. Terraform CLI is not installed for those Go-only tests.
- Tag-triggered releases must pass unit tests, focused race tests, build, lint, deterministic generation, and a generated-diff check before GoReleaser can access signing secrets.
- Removed the unused `main.commit` linker assignment because the main package declares only `version`.
- Added the `hans-m-song/awscontrib` source address to maintained and generated provider examples and documented the `0.1.0` feature set.

### Documentation generation

- `terraform-plugin-docs` 0.25.0 internally installs schema-export providers beneath `registry.terraform.io/hashicorp/<name>`; this temporary address is expected and does not change the published namespace.
- Generation failed with PATH Terraform CLI 1.15.8 but succeeded with an explicit Terraform CLI 1.14.0 subprocess. The generator now pins `--tf-version 1.14.0`, and two consecutive generations completed without second-run drift.

### Signing boundary

- The owner reports that GitHub Actions secrets for the private key and passphrase are configured and the corresponding public key is registered with the Terraform Registry.
- Secret values and the local GPG keyring were not inspected. End-to-end signing remains unverified until a release workflow produces a detached checksum signature.
- Exported PGP files were detected as untracked files in the repository directory. Their exact names are ignored to prevent accidental staging; the files were not read or deleted and must be moved to secure storage or removed by the owner.

## 2026-08-19 — CI generation dependency correction

- The CI generation job failed because `make generate` invokes `terraform fmt` before tfplugindocs, while Terraform CLI setup had been removed after pinning tfplugindocs' separate schema-export subprocess.
- Restored `hashicorp/setup-terraform` with Terraform CLI 1.14.0 in both the test workflow generation job and the release workflow verification job.
- Retained tfplugindocs' independent `--tf-version 1.14.0` pin. Local generation and workflow YAML parsing passed after the correction.

## 2026-08-19 — Plural queue quick-connect associations

### Evidence and correction

- A real provider run returned HTTP 429 `TooManyRequestsException` from `AssociateQueueQuickConnects` after the AWS SDK exhausted its default three attempts.
- The owner chose request reduction through batching and explicitly declined provider-level `max_retries` and `retry_mode` configuration. Provider configuration therefore remains limited to `profile` and `region`; standard AWS SDK and shared-configuration retry controls remain external.
- Amazon Connect accepts 1 through 50 quick-connect IDs per associate request. The resource does not impose 50 as a total set limit; it chunks larger declared sets into requests of at most 50 IDs.

### Superseding association contract

- Before the first published release, replaced `awscontrib_connect_queue_quick_connect_association` with `awscontrib_connect_queue_quick_connect_associations`.
- The resource requires an unordered, nonempty `quick_connect_ids` set and owns only that declared additive subset. Create associates missing declared IDs, read retains the intersection of declared and remote membership, and delete removes only declared IDs that remain present.
- Unrelated queue associations are preserved. Overlapping ownership of the same edge across resource instances or Terraform states is unsupported.
- Import uses `instance_id:queue_id:quick_connect_id[,quick_connect_id...]`. Every component must be a UUID; duplicate quick-connect IDs are rejected and IDs are sorted before state import.
- Provider-local `{instance_id, queue_id}` mutation serialization remains. Reconciliation now also treats the SDK's typed `TooManyRequestsException` as transient, without changing the SDK mutation retry budget.

### Verification

- Deterministic tests cover associate and disassociate chunking beyond 50 IDs, empty and invalid set validation, subset preservation, partial and total drift, pagination, canonical import, transient reconciliation, and queue-local concurrency.
- Full unit tests, focused race tests, build, lint, and generated documentation passed. Two consecutive generations produced identical reference checksums. Independent testing found no release blocker. No real AWS calls were made during verification.

## 2026-08-19 — Unknown quick-connect IDs during planning

- A same-apply configuration referenced computed `quick_connect_id` values before their resources existed. Terraform correctly represented those set elements as unknown during planning.
- The custom set validator incorrectly decoded the set into `[]string`; Go strings cannot represent Terraform unknown values, so Framework returned `Value Conversion Error` before apply.
- The validator now decodes elements as Framework `types.String` values, skips UUID validation only for unknown elements, and continues to reject null, empty, and known-invalid values.
- CRUD and import conversions remain strict because apply-time values must be known before AWS requests are built.
- Full unit tests, focused race tests, build, and lint passed. Independent behavioral and race verification passed; the independent full-lint invocation was blocked by its isolated golangci-lint environment, while the parent `make lint` completed with zero issues. No real AWS calls were made.

## 2026-08-19 — Approved Connect lifecycle expansion

### Queue association updates

- The owner approved changing `quick_connect_ids` in place while retaining replacement semantics for `instance_id` and `queue_id`.
- Update reconciliation compares prior ownership, planned ownership, and complete remote membership under the existing `{instance_id, queue_id}` coordinator.
- Removed owned IDs are processed before additions. This reduces the risk of an add-first failure when the queue is at its association quota, but a failed apply can temporarily remove an old association before its replacement is added.
- AWS mutations are not treated as a transaction. Successful earlier batches are not rolled back after a later failure; state is not advanced, refresh exposes remote completion, and a subsequent apply reconciles the remainder.

### Exact lookup data sources

- `awscontrib_connect_phone_number` uses paginated `ListPhoneNumbersV2`, a conservative server prefix of at most 11 total characters, and exact full-number comparison client-side. Zero and multiple exact matches are errors.
- `awscontrib_connect_contact_flow_module` uses paginated `SearchContactFlowModules`, sends a `CONTAINS` criterion only when the configured name satisfies the documented 2–25-character constraint, and always enforces exact equality client-side. A separate contact-flow data source is omitted because the HashiCorp AWS provider already supplies one.
- The pinned Connect SDK `v1.189.0` returns full contact-flow-module objects from search. External invocation configuration is deliberately outside the initial Terraform schema; requested content, hash, settings, state, status, version metadata, and tags are included.

### Hours and data-table boundaries

- Hours-of-operation overrides will be standalone resources rather than nested state. This maps to the dedicated create, describe, update, and delete API family and permits explicit attribute-removal behavior.
- Data-table metadata and its complete provider-managed attribute set are one authoritative resource. DEFAULT values are an explicit map keyed by attribute name; non-default records remain separate resources keyed by a nonempty, canonical composite primary-value map.
- The owner's real CLI observations on 2026-08-19 establish that omitting `PrimaryValues` from `BatchCreateDataTableValue` creates a concrete value with `RecordId` `DEFAULT`, including after an ordinary record exists. `ListDataTablePrimaryValues` does not return that DEFAULT record, while `ListDataTableValues` returns explicit DEFAULT values.
- The console may render an implicit empty Default row when no explicit DEFAULT values exist. Provider state must reflect stored API values rather than adopting that presentation-only row.
- The pinned SDK exposes no record CRUD API. Ordinary records are composed from batch value operations; composite primary values are represented as a sorted API slice and a Terraform map.
- The pinned SDK's `DataTableStatus` currently exposes only `PUBLISHED`, despite inconsistent generated prose mentioning `SAVED`. `SAVED` remains excluded until primary documentation or real-service evidence resolves the contradiction.

### Primary references

- https://docs.aws.amazon.com/connect/latest/APIReference/API_ListPhoneNumbersV2.html
- https://docs.aws.amazon.com/connect/latest/APIReference/API_SearchContactFlowModules.html
- https://docs.aws.amazon.com/connect/latest/devguide/hours-of-operation-api.html
- https://docs.aws.amazon.com/connect/latest/devguide/data-tables-api.html
- https://docs.aws.amazon.com/connect/latest/APIReference/API_BatchCreateDataTableValue.html
- https://github.com/hashicorp/terraform-provider-awscc/issues/2734

## 2026-08-19 — Hours-of-operation override lifecycle

- Implemented `awscontrib_connect_hours_of_operation_override` against the dedicated create, describe, update, and delete APIs.
- `instance_id`, `hours_of_operation_id`, and the computed remote override ID form identity; import uses `instance_id:hours_of_operation_id:override_id`.
- Schedule configuration is an unordered set and outbound API entries are sorted deterministically because AWS documents no response ordering and multiple intervals can share a day.
- `config` may be an explicit empty set and update sends a non-nil empty slice, which is the SDK's representable clear operation.
- Description and recurrence are optional on create. Removing either after creation forces replacement because the update serializer cannot send an explicit null, while the service rejects an empty description and an empty recurrence object.
- Recurrence exposes scalar month/day/occurrence fields because AWS permits at most one of each. The provider enforces documented ranges and mutual exclusion between month-day and weekday-occurrence.
- Unit, focused race, vet, lint, provider-registration, example-formatting, and two-generation checks passed. No real AWS calls were made.

## 2026-08-19 — Temporary verification storage

- Repeated isolated Go caches and a prior unsigned release-validation directory exhausted the local data volume during race testing.
- Explicit project-specific paths under `/private/tmp` were inspected and approximately 3 GB of generated test/build artifacts were removed. Repository files were not included. A read-only module cache remained partly undeleted because its files were permission-protected.

## 2026-08-19 — Direct Connect data-table lifecycle

- Implemented `awscontrib_connect_data_table` as the authoritative owner of table metadata, the complete set of attributes represented by the provider schema, and explicit DEFAULT values.
- Attribute maps are keyed by remote attribute name. Removing a key deletes the attribute and its values; renaming is therefore delete/create. Primary-to-non-primary demotion replaces the table because the pinned SDK omits `Primary:false`.
- DEFAULT values are created, updated, and deleted through batch value APIs with `PrimaryValues` omitted. Reads paginate all values and retain only concrete `RecordId` `DEFAULT` cells.
- Table create persists returned identity before child mutations so partial attribute/default failures remain recoverable. Later failed update batches do not advance planned state. Repeated pagination tokens and unsupported remote statuses are errors.
- Implemented `awscontrib_connect_data_table_record` for non-default records. Composite primary maps are nonempty and converted to a lexicographically sorted API slice; primary changes replace the resource.
- Record reads first resolve an exact composite key through paginated primary values, then read every cell for the resolved record ID. The `values` map is authoritative over the complete record, so remote additions enter state as drift.
- Batch create, update, and delete validate that every requested attribute is classified exactly once as success or failure and that returned primary values and record identity are consistent. Partial successful creates retain only unambiguous recoverable state; no automatic rollback occurs.
- Table and record constructors created by one provider instance share a `{instance_id, data_table_id}` coordinator. Independent tables remain parallel; cross-process serialization is not claimed.
- Tags and AWS attribute validation rules are deferred. Data-table tag mutation support is not documented, and the pinned SDK cannot reliably represent removal of multiple false/zero validation fields.
- Parent verification passed full tests, focused race tests, build, lint, and two genuine Terraform 1.14.0 documentation generations. No real AWS calls were made.

## 2026-08-20 — Hours override time-window DX

- Before publication, replaced the API-shaped `config` collection and nested `{hours, minutes}` objects with optional `time_windows` entries containing required `day`, `opens`, and `closes` attributes.
- Opening and closing times use strict, zero-padded `HH:MM` strings from `00:00` through `23:59`. The provider deliberately does not impose opening-before-closing or overlap rules because AWS midnight and interval semantics do not justify those assumptions.
- `time_windows` is optional and computed with a typed empty-set default. Omission and `[]` are identical in Terraform state and both serialize to a non-nil empty AWS `Config` slice, including when the final window is removed during update.
- `STANDARD` and `CLOSED` accept no windows. `OPEN` requires at least one known window. Day remains explicit and is never inferred.
- Focused and full tests, race tests, lint, schema validation, and two Terraform 1.14.0 documentation generations passed. No real AWS calls were made.

## 2026-08-20 — AWSCC data-table migration preparation

- Added a parallel awscontrib configuration for the three tables in the owner-supplied `data_tables.tf`; the source AWSCC configuration remains unchanged.
- Consolidated seven attribute resources and three explicit DEFAULT records into three `awscontrib_connect_data_table` resources. Three non-default records map to `awscontrib_connect_data_table_record` resources with string-valued maps.
- The current record resource cannot safely adopt existing non-default records: it has no importer and Create unconditionally calls `BatchCreateDataTableValue`. A non-destructive complete cutover is therefore blocked until record import support exists.
- The migration runbook requires every target table and record to be imported and reviewed before any old AWSCC state address is removed. It documents the loss of AWSCC validation rules and `ignore_changes` behavior as explicit migration decisions.
- Terraform formatting and structural mapping checks passed. No AWS, provider initialization, apply, import, or state mutation was performed.

## 2026-08-20 — Non-default data-table record import

- Added `awscontrib_connect_data_table_record` import using `instance_id:data_table_id:record_id`. `DEFAULT` and malformed identities are rejected.
- Import seeds only stable identity and performs no Amazon Connect mutation. The first refresh uses the record-ID filter on paginated `ListDataTablePrimaryValues`, locally retains the requested ID because AWS may ignore `RecordIds` after the first page, reconstructs the complete composite primary-value map, and then reads every remote record cell.
- Imported `values` adopt the complete remote non-primary value set under the existing authoritative ownership contract. A subsequent plan may delete remote cells omitted from configuration; the migration runbook requires targeted review before old AWSCC state is removed.
- Missing records are removed from state. Duplicate matching primary responses, malformed primary values, repeated pagination tokens, and the `DEFAULT` sentinel produce diagnostics.
- Full tests passed with Connect coverage 81.2% and provider coverage 95.7%; full ordinary and race suites passed independently; build and lint passed; two Terraform 1.14.0 documentation generations completed. No AWS calls were made.

## 2026-08-21 — Connect request-efficiency hardening

- AWS documents Amazon Connect API throttling per operation, shared by account and Region. Most Connect service operations have a steady rate of 2 requests per second and burst 5; actual account quotas can differ.
- One configured provider process now caches one Connect SDK client. A Smithy Finalize middleware inserted immediately after the pinned SDK's `Retry` middleware schedules every physical attempt, including retries, at one attempt per operation every 500 milliseconds with burst 1.
- A process-wide semaphore permits at most two Connect attempts in flight. Operation pacing occurs before semaphore acquisition so queued attempts for one API cannot consume both slots and starve an independent API. Scheduler waits honor context cancellation and use no background goroutines.
- Scheduling is deliberately process-local and best-effort. Provider aliases in independent processes, simultaneous Terraform runs, other providers, CLI commands, and external applications do not share it; no account-wide quota guarantee is claimed.
- All current paginators now use explicit documented-safe page sizes. Data-table refresh filters `ListDataTableValues` to `RecordIds: ["DEFAULT"]`; record reads retain record-ID filters; queue pagination now rejects repeated tokens.
- Data-table update skips unchanged metadata mutations and avoids the intermediate lock-refresh snapshot when DEFAULT values are unchanged. Correctness reads, lock-version refreshes for changed defaults, authoritative final refresh, batching, and drift semantics remain intact.
- Full unit tests passed with Connect coverage 81.4%, connections coverage 87.3%, and provider coverage 95.7%. Focused race tests, build, lint, two Terraform 1.14.0 documentation generations, and diff checks passed. No real AWS calls were made.

- A proposed `M8` records the request to expose resource names. Hours overrides and data tables already expose AWS names; queue association edges and data-table records have no intrinsic AWS resource name, so contract clarification is required before implementation.
- The owner subsequently confirmed that `M8` `name` means the AWS remote object's name when applicable. Terraform block labels, parent-resource names, and synthetic names are excluded. Hours overrides and data tables already qualify; queue association edges and data-table records remain unnamed because those managed remote objects have no intrinsic AWS name.
- Closed `M8` without source changes. The applicable AWS remote names were already exposed, and adding a queue name to an association set or primary values as a record name would misrepresent parent or identity data as the managed object's name.

## 2026-08-24 — Stable data-table identity planning

- Terraform Plugin Framework marks unconfigured computed attributes unknown during updates unless plan modification supplies a stable value. The computed data-table `id` therefore propagated an unknown value into replacement-only record `data_table_id`, causing false record replacement plans during in-place table updates.
- Added `stringplanmodifier.UseStateForUnknown()` to the data-table `id` and `arn` and the record `record_id`. Known identities now remain stable during updates and remain unknown during creation.
- Record identity semantics are unchanged: changing known `primary_values` requires replacement, while changing ordinary `values` remains an in-place authoritative reconciliation.
- Focused modifier tests, full unit tests, Connect race tests, formatting, lint with an isolated writable cache, and diff checks passed. No AWS calls were made.

## 2026-08-24 — Dependabot seven-day cooldown

- Added `cooldown.default-days: 7` to the root Go module, tools Go module, and GitHub Actions entries in `.github/dependabot.yml`.
- Existing schedules and dependency groups are unchanged. Under GitHub's documented semantics, cooldown applies to routine version updates and does not delay security updates.
- Local YAML parsing, exact-entry semantic checks, independent diff review, and whitespace validation passed. GitHub's live Dependabot validator was not invoked.

## 2026-09-16 — Planned `v0.5.0` hours override redesign

- Chose to retain one Terraform resource per Amazon Connect hours-of-operation override. Rejected an authoritative plural resource because AWS exposes only singular create, update, and delete operations, so collection mutation would be non-atomic and materially complicate partial-failure recovery.
- Planned a breaking `v0.5.0` schema with exactly one of `temporary_closure`, `temporary_hours`, `recurring_closure`, or `recurring_hours`. The current independent `effective_from`, `effective_till`, `override_type`, `time_windows`, and `recurrence` configuration attributes will not remain as a parallel public mode.
- Weekly recurrence will require an explicit weekday. Within `recurring_closure`, omitted `hours` means a full-day closure; `hours` is not named `closed_hours` because the enclosing intent already supplies that meaning.
- An owner-observed Amazon Connect console create payload for a weekly full-day closure on 2026-09-15 used `OverrideType: CLOSED`, `Config.Day: TUESDAY`, start and end `00:00`, and recurrence frequency `WEEKLY` with interval `1`. This corrects the prior assumption that a full-day recurring closure can be represented by an empty configuration.
- `v0.5.0` must add resource schema versioning and upgrade classifiable `v0.4.x` state without AWS calls. Unclassifiable legacy states must receive actionable diagnostics rather than semantic guesses. State migration cannot rewrite practitioner configuration.
- Temporary and partial-hour cases plus monthly and yearly recurrence payloads remain evidence gaps; implementation is blocked until the public contract is frozen.

## 2026-11-28 — Plural Connect discovery

The owner selected four plural data sources after confirming upstream singular data sources accept exact names. Tag filters require all pairs. Substring filters use local case-sensitive matching for consistent behavior across Connect fields. Pagination stays internal and results are sorted by Connect ID. Tagged quick-connect queries use SearchQuickConnects, superseding the initial list-only M2 proposal.

The owner accepted M2 and authorized publication as v0.4.9. This patch release preserves the v0.5.0 designation for the proposed hours-override redesign.
