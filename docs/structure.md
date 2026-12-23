# Repository structure

## Current layout

```text
.
├── main.go                         provider server entry point
├── internal/
│   ├── provider/                   provider schema, configuration, registration
│   ├── logging/                    Terraform action context and outcomes
│   ├── conns/                      AWS SDK configuration, shared clients, scheduling and attempt logs
│   └── service/
│       ├── connect/                Connect resources, data sources, coordinators, tests
│       ├── ssoadmin/               IAM Identity Center application grants and IAM authentication methods
│       └── directoryservicedata/   Direct group membership lifecycle and SID verification
├── examples/                       tfplugindocs example inputs
├── docs/                           generated references plus project docs
├── tools/                          separate module for generation tools
├── .github/workflows/              fixture-free CI and signed release automation
├── GNUmakefile                     build, test, lint, and generation commands
├── go.mod                          provider module
└── terraform-registry-manifest.json
```

The implemented packages follow the provider, connection, and service boundaries below. M19 adds standard queue discovery alongside the four M2 data sources.

## Implemented and planned layout

Registered lifecycle and lookup paths include:

```text
.
├── main.go
├── internal/
│   ├── provider/
│   │   ├── provider.go             metadata, schema, configuration
│   │   └── provider_test.go
│   ├── conns/
│   │   ├── config.go               AWS SDK v2 configuration
│   │   ├── client.go               cached service client factory
│   │   ├── tags.go                 provider tagging configuration data
│   │   ├── directory_pacing.go     shared directory read/write and client-wide quotas
│   │   ├── logging.go              per-attempt AWS metadata and safe error codes
│   │   ├── middleware.go           per-attempt Connect scheduling middleware
│   │   └── scheduler.go            operation pacing and in-flight bound
│   └── service/
│       └── connect/
│           ├── client.go           narrow Connect interfaces
│           ├── coordinator.go      provider-local queue-keyed mutation locks
│           ├── queue_quick_connect_associations_resource.go
│           ├── queue_quick_connect_associations_resource_test.go
│           ├── quick_connect_resource.go
│           ├── queues_data_source.go
│           ├── quick_connects_data_source.go
│           ├── profiles_data_source.go
│           ├── user_resource.go
│           ├── users_data_source.go
│           ├── discovery_tags.go    Connect search tag conditions
│           ├── phone_number_data_source.go
│           ├── contact_flow_module_data_source.go
│           ├── data_table_data_source.go
│           ├── hours_of_operation_override_resource.go
│           ├── data_table_coordinator.go
│           ├── data_table_resource.go
│           ├── data_table_tags.go      tag merge, state mapping, validation, reconciliation
│           ├── data_table_record_resource.go
│           └── *_test.go
├── examples/
│   ├── provider/provider.tf
│   ├── data-sources/
│   │   ├── awscontrib_connect_queues/data-source.tf
│   │   └── awscontrib_connect_quick_connects/data-source.tf
│   └── resources/
│       └── awscontrib_connect_queue_quick_connect_associations/
├── docs/
│   ├── overview.md                 maintained project documentation
│   ├── structure.md
│   ├── roadmap.md
│   └── data-sources/               generated reference documentation
└── .agents/
    ├── log.md                      durable decisions and lessons
    └── handoff.md                  session continuity
```

Provider, lifecycle-resource, and exact-lookup names are implemented. Plural discovery uses explicit registration in the same service package.

## Dependency boundaries

```text
Terraform CLI
     |
     v
main.go
     |
     v
internal/provider -------> internal/conns
     |                           |
     v                           |
internal/service/connect <-------+
     |
     v
Amazon Connect API
```

| Module | Owns | Must not own |
|---|---|---|
| `main` | server startup and build version | provider schema or AWS behavior |
| `provider` | provider identity, configuration, constructor registration | Amazon Connect mapping logic |
| `conns` | AWS SDK configuration, cached service client construction, and process-local request scheduling | Terraform schemas or service-specific CRUD/read logic |
| `service/connect` | schemas, API requests, pagination, mapping, diagnostics, tests | provider-wide configuration or other AWS services |
| `examples` | executable practitioner configurations used by documentation generation | generated prose |
| generated `docs/*` reference directories | generated provider reference output | hand-maintained design decisions |

Within `service/connect`, use narrow client interfaces per capability. Queue association mutations share a queue-keyed coordinator. Data-table, attribute, DEFAULT-value, and record mutations will share a separate `{instance_id, data_table_id}` coordinator because those operations consume lock versions from the same mutable table boundary. Lookup data sources and independently identified hours overrides do not require those locks.

```text
queue coordinator key: instance + queue
  └── queue quick-connect associations

table coordinator key: instance + data table
  ├── table metadata and attributes
  ├── DEFAULT values
  └── non-default record values
```

Service packages must not import `internal/provider` or sibling services. Shared packages require more than one demonstrated consumer.

## Logging boundary

Start provider configuration, resource and data-source configuration, CRUD, import, plan modification and custom configuration validation with `logging.Start`. Supply the literal receiver type and method, defer the returned finish function, and pass the returned context to helpers and clients. Write decision events with [tflog](https://developer.hashicorp.com/terraform/plugin/log/writing). Keep attribute validation and schema enumeration quiet.

The Connect, Directory Service Data and SSO Admin clients register a [Finalize middleware](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/middleware.html) after signing inside the retry loop. Each operation stack owns its attempt counter. Keep the field allowlist in [provider logging](overview.md#provider-logging) and never forward arbitrary service responses or diagnostic messages.

## IAM Identity Center boundary

`internal/conns` caches one SSO Admin client per configured provider and adds [write propagation conflicts](https://docs.aws.amazon.com/singlesignon/latest/APIReference/API_PutApplicationGrant.html) to the SDK retry policy. `internal/service/ssoadmin` owns the application ARN validator, narrow client interfaces, grant union mapping and IAM policy handling. The provider registers each constructor explicitly. The singular resource addresses a grant by ARN and type. The plural resource reads the complete grant set by ARN, compares unordered settings and applies per-type changes. The IAM method has independent ownership.

## Request scheduling boundary

Table DEFAULT refresh has a targeted read boundary:

```text
ListDataTableAttributes (all pages)
  -> sorted remote non-primary attribute names
  -> BatchDescribeDataTableValue (PrimaryValues: [])
  -> stored defaults + lock versions
```

Only the exact observed missing-value item message is treated as absence; other failures or malformed/incomplete replies abort refresh. Non-default record resources keep their existing record-ID-filtered reads.

All Connect resource and data-source constructors configured by one provider instance receive the same `conns.Client`, whose `Connect` method returns one cached SDK client. Its middleware runs after the SDK retry middleware so every physical attempt is scheduled independently.

```text
resource/data-source clients
           |
           v
cached awsconnect.Client
           |
           v
per-operation pacing + process-wide in-flight bound
```

Scheduling is process-local. It does not coordinate provider aliases that Terraform runs in independent processes, simultaneous Terraform runs, or other Connect callers. Service code must therefore continue to batch, filter, and paginate efficiently rather than treating pacing as quota ownership.

## Data-source test boundary

Give each discovery data source a narrow interface for its list or search operations so pagination, tag filters, and AWS errors can be exercised with fake clients.

Use Framework nested attributes rather than nested blocks for the new schema. Model `quick_connect_types` as an optional set attribute and `quick_connects` as a computed list nested attribute.

Unit tests should supply a fake implementation and cover:

- one page and multiple pages;
- absent and present `NextToken`;
- no results;
- each supported quick-connect type and propagation of the API filter;
- case-sensitive substring matching across all pages and AND-combined tag filters;
- lexicographic ordering by quick-connect ID regardless of API response order;
- AWS errors converted to actionable diagnostics.

No stable real-AWS fixtures are available. Mocked unit and framework tests are therefore the mandatory verification boundary. Any manual or automated real-AWS test requires separate authorization, must remain optional and gated by `TF_ACC`, and must be reported as unavailable rather than silently skipped when assessing release risk.

## Generated documentation boundary

`make generate` performs two operations:

1. formats Terraform examples;
2. invokes `tfplugindocs`.

Consequently, contributors edit Go schema descriptions and files under `examples/`, then commit the generated reference output. `docs/overview.md`, `docs/structure.md`, and `docs/roadmap.md` are maintained manually and must not contain the generated-file marker.

Schema export uses the Terraform CLI version pinned in `tools/tools.go`; it must not silently inherit an arbitrary PATH version. The release workflow reruns generation and requires a clean diff before signing begins.
