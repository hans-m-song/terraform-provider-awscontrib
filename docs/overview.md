# Project overview

## Goal

`terraform-provider-awscontrib` is planned as a focused provider for miscellaneous AWS capabilities that are absent from the HashiCorp AWS and AWS Cloud Control providers. Its publication address is `registry.terraform.io/hans-m-song/awscontrib`, its Terraform type name is `awscontrib`, and its Go module is `github.com/hans-m-song/terraform-provider-awscontrib`.

The first implemented feature was an Amazon Connect queue/quick-connect association resource. The provider now also includes in-place association reconciliation, exact phone-number and contact-flow-module lookups, standalone hours-of-operation overrides, direct data-table lifecycle management, and data-table lookup by ID or name. Milestone M2 adds plural discovery for quick connects, routing profiles, security profiles, and users.

## Current state

The Directory Service Data resource manages a single direct grant to a user, group or computer and supports read-only import. See [group membership](resources/directoryservicedata_group_member.md) for identity and drift behavior.

The provider bootstrap, Amazon Connect lifecycle resources, process-local request hardening, and lookup data sources are implemented.

- the Go module is `github.com/hans-m-song/terraform-provider-awscontrib`;
- the provider type is `awscontrib` and server address is `registry.terraform.io/hans-m-song/awscontrib`;
- provider configuration uses AWS SDK for Go v2 with optional `profile` and `region`; as of 2026-10-13, provider `default_tags` and `ignore_tags` blocks also carry resource tagging settings;
- `internal/conns` owns AWS configuration and client construction;
- one configured provider process reuses one Amazon Connect SDK client and paces every physical request attempt by API operation;
- `internal/service/connect` owns six resources, three singular lookup data sources, and five plural discovery data sources;
- scaffold resources, data sources, actions, functions, and ephemeral resources have been removed;
- registered resources manage users, quick connects, queue/quick-connect associations, hours-of-operation overrides, combined data tables, and composite-key data-table records;
- stable computed data-table and record identities are preserved during in-place planning so dependent records are not falsely replaced;
- registered data sources look up phone numbers by full number, contact-flow modules by exact name, and data tables by ID or exact name;
- maintained examples and generated reference documentation cover every registered surface;
- fixture-free CI runs the complete unit suite, focused race tests, build, lint, and deterministic documentation generation;
- tag-triggered releases run the same repository-controlled verification before signed GoReleaser packaging.
- routine Dependabot updates for both Go modules and GitHub Actions observe a seven-day release cooldown, while security updates remain exempt under GitHub's cooldown semantics.

The implementation is fixture-free: mocked and Framework tests are required, while no real Amazon Connect acceptance result is claimed.

Milestone `M11` proposes a breaking `v0.5.0` redesign of the singular hours-of-operation override resource. The public schema will express one of four practitioner intents—temporary closure, temporary replacement hours, recurring closure, or recurring open hours—instead of exposing independent AWS type, recurrence, and time-window fields. Canonical `v0.4.x` state will be upgraded in place; unclassifiable legacy combinations will fail with migration guidance rather than being guessed. Implementation remains blocked on complete AWS payload evidence and contract approval.

Documentation schema export is pinned to Terraform CLI 1.14.0. `terraform-plugin-docs` 0.25.0 failed to load its temporary provider installation with Terraform CLI 1.15.8 on 2026-08-18, while the same generation completed with 1.14.0. This tooling pin does not change the provider's documented Terraform CLI compatibility baseline.

## Planned stack

| Concern | Planned choice | Basis |
|---|---|---|
| Provider SDK | Terraform Plugin Framework, protocol 6 | The scaffold and registry manifest already use protocol 6; Framework is HashiCorp's recommended SDK for new providers. |
| AWS integration | AWS SDK for Go v2 | Current `terraform-provider-aws` guidance requires SDK v2 and Plugin Framework for new resources and data sources. |
| Packaging | Service-oriented modular monolith | Keeps provider configuration separate from Amazon Connect behavior without importing the AWS provider's scale-specific machinery. |
| Documentation | Schema and examples generate reference docs | This is the existing `tfplugindocs` workflow in `tools/tools.go`. |
| Testing | Unit and Framework tests; optional gated smoke tests | No stable real-AWS fixtures are available, so deterministic mocked verification is the required gate. |

The compatibility baseline is Terraform CLI 1.0 or newer and Go 1.26. Protocol 6 officially supports Terraform 1.0 and later. Go 1.26 aligns with the current `terraform-provider-aws` development baseline as observed on 2026-08-18; the exact patch version must be pinned consistently in `go.mod`, `tools/go.mod`, CI, and contributor documentation during bootstrap.

Provider configuration must support the AWS shared configuration and credentials files, including explicit `profile` selection. At implementation time, select the most well-supported maintained integration. Prefer stable AWS SDK for Go v2 APIs. Reuse a HashiCorp AWS configuration helper only if its then-current release status, maintenance, documentation, and upstream adoption make it better supported than direct SDK configuration. Record the evidence and pinned version; do not preserve a dependency merely because it was previously considered.

## IAM Identity Center applications

Use the application ARN from [aws_ssoadmin_application](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/ssoadmin_application) with either of these resources.

> **Warning:** Choose one grant ownership model per application ARN across all workspaces. Combining singular and plural resources can delete grants or cause repeated changes.

- [Application grants](resources/ssoadmin_application_grants.md) owns the complete set. Import by ARN if grants already exist. Review the first plan carefully. An omitted grant or a false switch removes that grant. An ARN alone enforces an empty set. Destroy removes all grants. The provider [lists every page](https://docs.aws.amazon.com/singlesignon/latest/APIReference/API_ListApplicationGrants.html) and updates only the differences. A change to the set updates the resource in place.
- [Application grant](resources/ssoadmin_application_grant.md) manages one grant per application and [AWS grant type](https://docs.aws.amazon.com/singlesignon/latest/APIReference/API_Grant.html). Set one of `authorization_code`, `jwt_bearer`, `refresh_token = true` or `token_exchange = true`. Redirect URIs, issuers and audiences are unordered sets. Combine each issuer’s audiences in one entry. Changing the selected type replaces the grant.
- [Application authentication method](resources/ssoadmin_application_authentication_method.md) manages the IAM method and its entire [actor policy](https://docs.aws.amazon.com/singlesignon/latest/userguide/iam-auth-access-using-resource-based-policies.html). Use `jsonencode` and grant access only to the intended principals. The policy is stored in Terraform state.

An application ARN change replaces either resource. Other settings update in place. Refresh reads the selected configuration and detects external deletion. Destroy deletes that configuration, including after import. Replacing or deleting a grant or method can interrupt token requests.

Import existing settings before applying. The provider checks for an existing configuration before writing, but the [grant](https://docs.aws.amazon.com/singlesignon/latest/APIReference/API_PutApplicationGrant.html) and [method](https://docs.aws.amazon.com/singlesignon/latest/APIReference/API_PutApplicationAuthenticationMethod.html) writes are separate from this check. Avoid concurrent writes. AWS applies changes one grant at a time. After an interrupted apply, refresh and review the plan before retrying. If creation failed without recording state, check AWS and import any existing settings first.

## Provider logging

Use `TF_LOG_PROVIDER=DEBUG terraform validate` to inspect offline validation. For an authorized Terraform operation, set `TF_LOG_PROVIDER=TRACE` to include individual AWS attempts. Terraform's [logging controls](https://developer.hashicorp.com/terraform/plugin/log/managing) apply across the run. A global `TF_LOG` setting takes precedence.

Filter for `@module=awscontrib`. The `caller` field names the originating Go method, for example `groupMemberResource.Create`. It follows the action through helper functions and AWS attempts. Terraform's `@caller` identifies the source line that wrote the log. Use `tf_req_id` when available to separate concurrent requests.

| Level | Events |
|---|---|
| ERROR | Failed provider action with diagnostic counts. If the latest recorded AWS attempt failed, `last_aws_operation` and `last_aws_error_code` describe that attempt. |
| WARN | AWS throttling, subsequent SDK attempts and actions that completed with warnings. |
| INFO | Adoption and preparation of import state. |
| DEBUG | Action start and finish, elapsed milliseconds, outcome, diagnostic counts, discovery totals and reconciliation decisions. |
| TRACE | Page summaries and individual AWS requests and results. Each attempt includes `service`, `operation` and `attempt`. Results include `duration_ms`, `outcome`, HTTP `status` when available and a safe `error_code` on failure. |

An attempt number starts at one for each SDK call, including a new page. An attempt can fail before a successful retry. Use the action outcome to determine whether the provider returned an error. The last failed attempt is context only and may have been handled by the provider.

Provider-authored events use fixed labels, counts, flags and selected AWS error codes. They exclude request and response bodies, headers, URLs, pagination tokens, resource IDs, names, tag contents, credentials, state, raw errors and diagnostic text. Terraform, SDKs and other providers may emit sensitive details independently. Review and redact captured output before sharing.

## Connect request scheduling

Amazon Connect normally limits each service API operation to a steady rate of 2 requests per second with a burst limit of 5, subject to documented exceptions and account-specific quota changes. Quotas are shared by AWS account and Region, rather than isolated by Connect instance. See [Amazon Connect API throttling quotas](https://docs.aws.amazon.com/connect/latest/adminguide/amazon-connect-service-limits.html#connect-api-throttling-quotas).

Each configured provider process reuses one Connect SDK client. A Smithy `Finalize` middleware placed immediately after the AWS SDK `Retry` middleware paces every physical attempt, including retries, through an operation-specific 500-millisecond interval with burst 1. A process-wide semaphore permits at most two Connect attempts in flight. Both waits honor Terraform cancellation, while the standard AWS SDK retryer remains responsible for transient-error classification, jitter, and backoff.

```text
concurrent Terraform RPCs
          |
          v
two-attempt process semaphore
          |
          v
operation bucket: one attempt per 500 ms, burst 1
          |
          v
Amazon Connect
```

This is deliberate best-effort request smoothing, not account-wide quota enforcement. Separate provider configurations, provider processes, Terraform runs, AWS providers, CLI commands, and external applications do not share the scheduler. Paginated operations use explicit page sizes, and record refreshes retain their record-ID filters. Table refresh lists all attributes, then requests defaults for every remote non-primary attribute through `BatchDescribeDataTableValue` with explicit empty primary values. It does not scan ordinary record values.

## Implemented association contract

The resource manages an additive subset of queue-to-quick-connect relationship edges:

```text
instance_id + queue_id + quick_connect_ids (set)
        |
        |-- Create: ListQueueQuickConnects, then AssociateQueueQuickConnects
        |            for declared IDs that are missing (batches of at most 50)
        |-- Read:   paginated ListQueueQuickConnects, retaining the
        |            intersection with the declared IDs
        `-- Delete: DisassociateQueueQuickConnects for owned IDs that are
                   present (batches of at most 50)
```

`instance_id`, `queue_id`, and `quick_connect_ids` are required. `instance_id` and `queue_id` are replacement-only. The unordered UUID set `quick_connect_ids` changes in place by reconciling prior ownership, planned ownership, and complete remote membership under the existing queue lock. Create does not adopt unrelated queue associations; read reports partial drift through the declared IDs that remain associated and removes state when none remain; delete disassociates only owned IDs that are present, preserving unrelated associations.

Overlapping ownership of the same instance, queue, and quick-connect ID across resource instances or Terraform states is unsupported. Mutations targeting the same instance and queue share a provider-local keyed coordinator, while independent queues are not globally serialized. AWS does not document cross-process serialization.

Import uses `instance_id:queue_id:quick_connect_id[,quick_connect_id...]`. IDs must be UUIDs, duplicate IDs are rejected, and the imported set is sorted into canonical state.

## Direct Connect lifecycle

The implemented feature set after association reconciliation is:

```text
exact lookup data sources
  ├── phone number by full number
  ├── contact-flow module by exact name
  └── data table by ID or exact name

standalone hours-of-operation override
  └── explicit create/read/update/delete and removal semantics

combined data table
  ├── table metadata
  ├── complete managed attribute set
  └── explicit DEFAULT values
        |
        v
non-default data-table record
  ├── composite primary-value map
  └── authoritative value map
```

The phone-number lookup may use `PhoneNumberPrefix` to narrow the AWS result set, but it must paginate and enforce equality against the full configured number. The contact-flow-module lookup likewise enforces exact name equality after complete pagination. A contact-flow lookup is deliberately omitted because the HashiCorp AWS provider already supplies one.

The data-table lookup accepts exactly one of `data_table_id` or `name` within an instance. ID lookup calls `DescribeDataTable`; name lookup paginates `SearchDataTables`, enforces exact name equality, then describes the matching ID. It returns the remote ID, ARN, name, and table metadata without taking ownership of the table.

Hours overrides are modeled separately from their parent hours-of-operation resource. This gives Terraform a distinct remote identity and lets update code send explicit removals instead of relying on ambiguous nested optional/computed state. Schedule input uses an optional `time_windows` set with required `day` and zero-padded `opens`/`closes` strings. Omission is a canonical empty set: `STANDARD` and `CLOSED` may represent full-day closure without boilerplate, while `OPEN` requires at least one window.

The data-table resource combines table metadata and its complete managed attribute set because attributes are structurally subordinate to the table. The schema represents attribute type, description, and primary-key membership; AWS attribute validation rules remain deferred because their removal/update behavior is not reliably representable through the pinned SDK. Explicit default values are keyed by attribute name and created with `PrimaryValues` omitted. Refresh identifies defaults by absent or empty primary values, irrespective of their record ID; absence of a configured default means no stored default even if the console renders an implicit empty row. Non-default records remain separate resources and expose composite primary values as a map whose API representation is sorted by attribute name.

As of 2026-10-06, hours override `override_type` is optional and computed. Omitted creation delegates type selection to Amazon Connect and reads back its response without assuming a `STANDARD` default. Removing a configured type retains the stored behavior; explicit `STANDARD`, `OPEN`, and `CLOSED` remain supported. An absent remote type maps to null.

As of 2026-10-09, successful table Create and Update preserve the exact planned DEFAULT map after their final refresh. Ordinary Read remains authoritative for drift and retrieves defaults by attribute name with empty primary values, irrespective of record ID. It queries all remote non-primary attributes, including ones absent from configuration, so import and default deletion remain authoritative. The exact observed per-item message `Value not found.` means no stored default; other failures and unusable responses return diagnostics. This message is owner-observed behavior, not a documented stable error code. The corrected provider has not yet been verified against AWS.

Table refresh requires `connect:BatchDescribeDataTableValue` permission. See the [batch describe API](https://docs.aws.amazon.com/connect/latest/APIReference/API_BatchDescribeDataTableValue.html) and [AWS authorization reference](https://docs.aws.amazon.com/service-authorization/latest/reference/list_connect.html). The pinned SDK serializes non-nil empty primary-value slices as `[]`, matching the owner-tested CLI request.

## Data-table tagging

As of 2026-10-13, provider `default_tags { tags = ... }` and `ignore_tags { keys = ... key_prefixes = ... }` settings apply to `awscontrib_connect_data_table`. The resource exposes optional `tags` and computed `tags_all`. Resource values override provider defaults; `tags_all` contains effective non-system, non-ignored tags. Unknown provider tagging values fail configuration before client loading; unknown resource tag values defer planning.

Create sends merged tags through `CreateDataTable`. Update compares actual described tags with the desired map, removes obsolete keys through `UntagResource`, then adds or changes values through `TagResource` under the existing table coordinator. Unchanged tags require no tag mutation. Refresh reports external non-ignored tags and missing or changed configured tags; the next apply reconciles them to configuration. Import reads tags without mutation, and a subsequent plan may remove imported tags absent from configuration. Explicit resource tags equal to defaults remain explicit after refresh.

AWS system tags and keys matching `ignore_tags` are preserved. Do not also configure ignored keys in resource `tags`, because refresh omits those keys and produces persistent differences. Resource deletion uses `DeleteDataTable`; it does not separately remove tags from the deleted object or its parent instance. Data sources continue to report remote tags without applying resource defaults or ignore rules.

Tag operations require `connect:TagResource` and `connect:UntagResource` permissions. [CloudFormation documents in-place data-table tag updates](https://docs.aws.amazon.com/AWSCloudFormation/latest/TemplateReference/aws-resource-connect-datatable.html), while Connect's tagging support matrix and IAM resource lists omit data tables. Direct mutation through the [tag](https://docs.aws.amazon.com/connect/latest/APIReference/API_TagResource.html) and [untag](https://docs.aws.amazon.com/connect/latest/APIReference/API_UntagResource.html) APIs is implemented from their ARN-based contracts; live data-table behavior remains unverified. The public convention follows [HashiCorp's tagging guide](https://github.com/hashicorp/terraform-provider-aws/blob/main/docs/resource-tagging.md).

## Connect discovery

Each plural data source requires an instance ID and returns a list of summaries sorted by Connect ID. An empty list means no matches. The provider follows continuation tokens internally and reports an error if a page fails. There is no synthetic query ID.

| Data source suffix | Optional filters besides `tags` |
|---|---|
| `connect_queues` | `name_contains` (standard queues only) |
| `connect_quick_connects` | `name_contains`, `quick_connect_types` |
| `connect_routing_profiles`, `connect_security_profiles` | `name_contains` |
| `connect_users` | `username_contains`, `first_name_contains`, `last_name_contains` |

Queue discovery requests only standard queues through [ListQueues](https://docs.aws.amazon.com/connect/latest/APIReference/API_ListQueues.html) or, for nonempty tags, [SearchQueues](https://docs.aws.amazon.com/connect/latest/APIReference/API_SearchQueues.html). Both paths exclude agent queues.

Substring comparisons are literal and case-sensitive. Filters combine with AND. A quick connect may match any selected type. An email-shaped login is a username. A nonempty tag map requires every specified key/value pair and selects the AWS search API. Omitting tags or supplying an empty map imposes no tag constraint. Quick connects and profiles use their list APIs for untagged queries. Users use SearchUsers for all queries. Provider resource tagging defaults and ignore rules do not modify discovery filters.

When granting IAM access, check the corresponding list or search action and its dependent actions in the [Connect service authorization reference](https://docs.aws.amazon.com/service-authorization/latest/reference/list_connect.html). Adding a tag filter can switch a query from a list operation to a search operation.

## Connect user and quick connect provisioning

The user and quick connect resources create new objects by default. With `adopt_existing = true`, their first apply looks up the exact, case-sensitive username or name in the specified instance. The provider adopts a unique match and reconciles the configured settings, or creates the object after a complete lookup finds no match. The provider rejects a same-name quick connect of a different type. An existing user's password is preserved. Providing a write-only password for a new Connect-managed user requires Terraform 1.11 or later.

The adoption decision happens during apply. Terraform's initial plan shows a create action. After onboarding, the resources use the stored AWS ID and expose whether the object was adopted. Import uses `instance_id:user_id` or `instance_id:quick_connect_id` and reads remote settings without mutation. Destroy retains adopted and imported objects by default and deletes objects created by these resources. Assign each remote object to a single Terraform resource address across workspaces. The quick connect resource exposes its ID for the existing queue association resource.

To allow deletion of an adopted or imported user or quick connect, set `destroy_adopted = true` and apply while the resource is still in the configuration. Then remove the declaration and apply again, or run destroy. The saved flag also applies to the old object during replacement. To restore retention after enabling the flag, apply `destroy_adopted = false` before removing or replacing the resource. A Terraform `removed` block with `destroy = false` still hands the object off without deleting it.

Use the default destroy-before-create ordering for replacement with the same username or name when adoption is enabled. With `create_before_destroy`, Terraform can adopt the object that the old resource still owns and then delete it when destroying the old resource. A retained object can be adopted again after a destroy-before-create replacement.

Adoption requires permission to list and describe the chosen object. A user can be adopted with only `instance_id`, `username`, and `adopt_existing = true`. Omitted routing and security profiles are read into state and left unmanaged. If the user is absent, both profile inputs are required to create it.

Omitting `tags` leaves adopted and imported users' tags unmanaged, including keys covered by provider defaults. An explicit `tags` map opts into normal tag reconciliation. On resources whose tags are managed, reconciliation can remove existing tags absent from the configured and default tags and outside `ignore_tags`.

See [user provisioning](resources/connect_user.md) and [quick connect provisioning](resources/connect_quick_connect.md) for examples and lifecycle details.

## Provider precedents

Use [`terraform-provider-aws`](https://github.com/hashicorp/terraform-provider-aws) as the primary precedent for AWS SDK configuration, service packages, diagnostics, and acceptance testing. New AWS provider resources and data sources are expected to use AWS SDK for Go v2 and Terraform Plugin Framework.

Use [`terraform-provider-awscc`](https://github.com/hashicorp/terraform-provider-awscc) only as secondary evidence for a large Plugin Framework provider. Its Cloud Control schema generation model does not match this provider's direct, service-specific APIs.

Do not reproduce either provider's scale-specific abstractions until this repository has evidence for them.

## Source references

- [Terraform Plugin Framework overview](https://developer.hashicorp.com/terraform/plugin/framework)
- [Framework provider configuration](https://developer.hashicorp.com/terraform/plugin/framework/providers)
- [Configuring data sources](https://developer.hashicorp.com/terraform/plugin/framework/data-sources/configure)
- [Framework acceptance tests](https://developer.hashicorp.com/terraform/plugin/framework/acctests)
- [Terraform write-only resource arguments](https://developer.hashicorp.com/terraform/plugin/framework/resources/write-only-arguments)
- [Amazon Connect `CreateUser`](https://docs.aws.amazon.com/connect/latest/APIReference/API_CreateUser.html)
- [Amazon Connect `ListUsers`](https://docs.aws.amazon.com/connect/latest/APIReference/API_ListUsers.html)
- [Amazon Connect `UpdateUserPhoneConfig`](https://docs.aws.amazon.com/connect/latest/APIReference/API_UpdateUserPhoneConfig.html)
- [Amazon Connect `CreateQuickConnect`](https://docs.aws.amazon.com/connect/latest/APIReference/API_CreateQuickConnect.html)
- [Amazon Connect `ListQuickConnects`](https://docs.aws.amazon.com/connect/latest/APIReference/API_ListQuickConnects.html)
- [Amazon Connect `SearchQuickConnects`](https://docs.aws.amazon.com/connect/latest/APIReference/API_SearchQuickConnects.html)
- [Existing singular `aws_connect_quick_connect` data source](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/connect_quick_connect)
- [Terraform protocol 6 compatibility](https://developer.hashicorp.com/terraform/plugin/framework/provider-servers)
- [Framework attribute and collection semantics](https://developer.hashicorp.com/terraform/plugin/framework/handling-data/attributes)
- [AWS Cloud Control provider documentation](https://registry.terraform.io/providers/hashicorp/awscc/latest/docs)

## Verification limitations

- No stable Amazon Connect fixture exists.
- Provider behavior is verified with fake AWS clients, Framework tests, race testing, build, lint, and generated-document checks.
- A real-AWS smoke test requires separate authorization and must be reported as supplementary evidence.
