## Unreleased

- Manage IAM Identity Center application grants individually or as a complete set, and manage IAM authentication methods with import, drift detection and in-place configuration updates.

## 0.4.14 (2026-12-14)

- Add `awscontrib_connect_queues` to discover standard Amazon Connect queues by instance, case-sensitive name substring and tags.
- Add structured provider logging with a `caller` field, action outcomes and per-attempt AWS metadata at TRACE.

## 0.4.13 (2026-12-11)

- Pace Directory Service Data reads and writes per directory and allow at least six total SDK attempts for retryable requests. Higher configured limits still apply.
- Preserve known group and member SIDs when AWS acknowledges a membership grant and the confirmation read fails.

## 0.4.12 (2026-12-06)

- With `adopt_existing = true`, accept only the instance ID and username for an existing Connect user and preserve omitted profiles and tags.
- Add `destroy_adopted` for opt-in deletion of adopted or imported Connect users and quick connects.

## 0.4.11 (2026-12-03)

- Add `awscontrib_connect_user` and `awscontrib_connect_quick_connect` with opt-in adoption of existing objects and retention of adopted or imported objects on destroy.

## 0.4.10 (2026-12-01)

- Add `awscontrib_directoryservicedata_group_member` to manage and import individual direct grants in AWS Managed Microsoft AD.

## 0.4.9 (2026-11-28)

FEATURES:

* **Data sources:** discover Connect quick connects, routing profiles, security profiles, and users with tag and substring filters and automatic pagination.

## 0.4.8 (2026-10-14)

ENHANCEMENTS:

* **Tagging:** add provider `default_tags` and `ignore_tags`, plus data-table `tags` and computed `tags_all`, with in-place reconciliation, drift detection, and import discovery. Direct data-table tag mutation remains unverified against AWS.

## 0.4.5 (2026-10-06)

ENHANCEMENTS:

* **Resource:** make hours-of-operation `override_type` optional. Omitted creation delegates type selection to Amazon Connect and reads the returned type into state; removing configured type retains stored behavior.

## 0.4.4 (2026-09-24)

FEATURES:

* **Data Source:** add `awscontrib_connect_data_table` lookup by ID or exact name within an Amazon Connect instance.

MAINTENANCE:

* **Dependabot:** wait seven days before routine dependency version updates; security updates are exempt.

VERIFICATION:

* Mocked and Terraform Plugin Framework checks cover both data-table lookup modes, pagination, exact matching, and errors. No real Amazon Connect fixture was used.

## 0.1.0

FEATURES:

* **Provider:** add the `hans-m-song/awscontrib` provider with AWS SDK for Go v2 configuration and optional profile and region settings.
* **Resource:** add `awscontrib_connect_queue_quick_connect_associations` for managing an additive set of Amazon Connect queue/quick-connect associations, with 50-ID request batching and canonical multi-ID import.
* **Resource:** support in-place reconciliation of `quick_connect_ids` while preserving unrelated queue associations.
* **Resource:** add `awscontrib_connect_hours_of_operation_override` with CRUD, composite import, recurrence validation, and explicit removal semantics.
* **Resource:** add `awscontrib_connect_data_table` for authoritative table attributes and explicit DEFAULT values.
* **Resource:** add `awscontrib_connect_data_table_record` for authoritative records with composite primary keys.
* **Data Source:** add exact lookup of Amazon Connect phone numbers and contact-flow modules.

VERIFICATION:

* Automated verification uses deterministic mocked and Terraform Plugin Framework tests. No stable Amazon Connect fixture is available, so real-AWS acceptance tests were not run.
