# AGENTS.md — LFX V2 Project Service

This guide provides essential information for AI coding agents working with the LFX V2 Project Service codebase. It includes build commands, architecture patterns, and key technical decisions.

> **Central LFX skills:**
> - `/lfx-skills:lfx`: cross-repo routing, "where does X live" questions, owner/peer repos, missing checkouts.
> - `/lfx-skills:lfx-platform-architecture`: platform composition, V2 service classes (native, wrapper, proxy, platform), write/read/access-check flows, cross-service responsibilities, NATS/KV ownership, handoff points across Self Serve, FGA, indexer, query, Heimdall, OpenFGA, Helm, ArgoCD.
>
> **Repo-local project-service skills and docs:**
> - `/project-service-dev` at `.claude/skills/project-service-dev/` auto-attaches on Go and service paths and owns logging, errors, request context, pagination, generated-code boundary, NATS/KV publishing, tests, formatting, linting, and license headers for this repo.
> - `/project-service-pr-readiness` checks pre-PR shape only: branch/JIRA/conventional commits/rebase/DCO+GPG/diff size/protected files.
> - `/project-service-preflight` runs the mechanical Go pre-PR pipeline after readiness: working tree, license, formatting, lint, build, tests, protected files, commit verification, generated-code freshness, and change summary. Readiness then preflight is the `Preflight` value of [Pre-PR review](#pre-pr-review).
> - `/project-service-learnings-reviewer` at `.claude/skills/project-service-learnings-reviewer/` is the repo-owned review knowledge-base brain loaded by the knowledge-base reviewer of the pre-PR review round (see [Pre-PR review](#pre-pr-review)) — not a skill a developer invokes by hand.
>   Guidance names it by this `/...` form; the `SKILL.md` frontmatter and the directory path under `.claude/skills/` are written without the slash.
> - Repo-local docs under `docs/` own concrete subjects, payloads, emitted contracts, and domain behavior; this repo's chart owns project-service Helm values and templates. Start with [docs/service-overview.md](docs/service-overview.md) for what the service manages, its KV key layout and how a write travels.
> - If the central plugin is missing, install with `/plugin marketplace add linuxfoundation/lfx-skills` then `/plugin install lfx-skills@lfx-skills`.

## Developer Standards

These rules apply to all contributors and AI agents working in this repo. Read this section first — it governs commit signing, message format, PR shape, and data hygiene across all work.

Not a review finding (2026-09-29): branch name, a missing `LFXV2-NNNN` reference, conventional-commit shape, DCO/GPG, rebase, diff size and protected-file notes are owned by the `commit-msg` hook and `/project-service-pr-readiness`, so a code reviewer does not report them; see `docs/reviews/knowledge-base/known-false-positives.md` § "PR-shape findings".

### Commit Signing

Every commit must carry both a GPG signature and a DCO sign-off:

```bash
git commit -s -S
# -s  adds: Signed-off-by: Your Name <your@email.com>
# -S  attaches a GPG signature
```

**One-time git config setup:**

```bash
# Tell git which key to use (replace with your key ID from the command below)
gpg --list-secret-keys --keyid-format LONG
git config --global user.signingkey <YOUR_KEY_ID>
git config --global commit.gpgsign true
```

For GPG key generation and uploading your public key to GitHub, see the [GitHub GPG documentation](https://docs.github.com/en/authentication/managing-commit-signature-verification).

If you forget the sign-off on the last commit, fix it with:

```bash
git commit --amend -s
```

### Commit Message Format

Follow Angular conventional commits. Jira tickets are optional — include one when the work has a known ticket, anywhere in the commit message (subject or body). The preferred placement is at the end of the subject line.

```text
type(scope): summary [LFXV2-NNNN]
```

| Part | Rule |
|---|---|
| `type` | Required: `feat` \| `fix` \| `docs` \| `test` \| `refactor` \| `chore` \| `build` \| `ci` \| `perf` \| `style` \| `revert` |
| `(scope)` | Optional but recommended; lowercase, e.g. `(project)`, `(nats)`, `(service)` |
| `!` | Optional breaking-change marker, placed after scope: `feat(api)!:` |
| `summary` | Lowercase first letter, imperative mood, no trailing period; max 72 chars total on first line |
| `[LFXV2-NNNN]` | Optional; include when a Jira ticket exists — omit entirely if there is none |

**Examples:**

```text
feat(project): add slug validation on create [LFXV2-1234]
fix(nats): handle stale KV entry on concurrent update [LFXV2-5678]
refactor(service): extract email renderer into dedicated package
docs: update NATS subject table in README
chore: bump golangci-lint to v1.62
feat(api)!: remove deprecated slug endpoint [LFXV2-9999]
```

The `commit-msg` hook enforces type format, lowercase summary, no trailing period, 72-char limit, and DCO sign-off (see Pre-commit Hooks below). Ticket inclusion and placement are conventions, not mechanically enforced.

### Pull Request Standards

**Title** — same pattern as the commit message:

```text
type(scope): summary [LFXV2-NNNN]
```

**Required description sections:**

```markdown
## Summary
What changed and why (2–4 bullet points).

## Ticket
[LFXV2-NNNN](https://linuxfoundation.atlassian.net/browse/LFXV2-NNNN)
*(Omit this section entirely if there is no associated Jira ticket.)*

## Changes
- Bullet describing each meaningful change made in this PR.

## API Changes
*(Required when the PR touches `api/`, `cmd/project-api/service_endpoint_*.go`,
or Goa design files. Omit this section entirely otherwise.)*

| Endpoint | Method | Change Type | Before | After | Breaking? |
|---|---|---|---|---|---|
| `/projects/:id` | PUT | New field | — | `display_name` | No |
```

### No PII in Source

**No production data may appear anywhere in committed files** — code, tests, comments, or documentation. This covers real names, email addresses, organization names, user IDs, and domain names from production or staging environments.

Approved fake-data conventions for tests and mocks:

| Data type | Approved pattern |
|---|---|
| Names | `Test User`, `Alice Example`, `Bob Fixture` |
| Emails | `*@example.com` — e.g. `alice@example.com` |
| UUIDs | Sequential: `00000000-0000-0000-0000-000000000001` |
| Orgs | `Test Org`, `Example Foundation` |
| Domains | `example.com`, `test.invalid` |

Real-looking names, corporate domains, or UUIDs that appear to come from production data must not appear even if slightly modified or "anonymized." When in doubt, make the data unmistakably fictional.

### Pre-commit Hooks

Hooks live in `.githooks/` and are installed by `make deps` (also available standalone as `make hooks`). Two hooks run on every commit:

**`pre-commit`** (runs before the message is written):
- Auto-formats staged `.go` files with `gofmt` and re-stages them
- Checks license headers across all tracked source files

**`commit-msg`** (runs after the message is written):
- Validates Angular conventional commit format
- Rejects a summary that starts uppercase or ends with a period, and a first line over 72 characters (it does not validate the Jira ticket)
- Verifies the `Signed-off-by:` DCO trailer is present

If a hook blocks your commit, fix the issue and re-run `git commit`. To amend a missing sign-off: `git commit --amend -s`.

## Project Overview

The LFX V2 Project Service is a RESTful API service that manages projects within the Linux Foundation's LFX platform. It provides CRUD operations for projects with built-in authorization and audit capabilities.

### Key Technologies

- **Language**: Go 1.27.5+
- **API Framework**: Goa v3 (code generation framework)
- **Messaging**: NATS with JetStream for event-driven architecture
- **Storage**: NATS Key-Value stores (no traditional database)
- **Authentication**: JWT with Heimdall middleware
- **Authorization**: OpenFGA for fine-grained access control
- **Container**: Chainguard distroless images
- **Orchestration**: Kubernetes with Helm charts

## Architecture Overview

The service follows **Clean Architecture** principles with clear separation of concerns:

```text
.github/                    # CI/CD workflow files for GitHub Actions

api/                        # API contracts
└── project/
    └── v1/
        ├── design/         # Goa API design specifications
        └── gen/            # Generated code (gitignored)

charts/                     # Helm charts containing kubernetes template files for deployments

cmd/project-api/            # Presentation Layer (HTTP entry point, Goa endpoint adapters)
├── service_endpoint.go    # Shared error mapping (handleError), health checks, JWT auth
├── service_endpoint_*.go  # Goa endpoint adapters (project, link, folder, document)
├── request_decoders.go    # Custom request decoders (create-project JSON, multipart document upload)
├── server.go              # HTTP server wiring (handler chain, listen address)
├── service.go             # ProjectsAPI adapter type (service and authenticator)
├── config.go              # Command-line flag and environment parsing
├── nats.go                # NATS connection setup, subscriptions, graceful shutdown
└── main.go                # Application entry point

cmd/project-cli/            # Operational CLI for repair, sync and inspection jobs (see its README)
├── commands/sync/         # Write commands: reindex-projects, rename-project-slug, document-audit-users, verify-global-grants
├── commands/inspect/      # Read-only checks: project, slug-index, orphans, index-drift, settings-access, children, parents
└── internal/              # fgaread (OpenFGA read client) and osdiff (OpenSearch diff helpers)

internal/                   # Core business logic
├── domain/                # Domain layer: repository/publisher interfaces, errors (errors.go), UID validation (uid.go), FGA and auth types
│   ├── models/           # Domain entities (project base and settings, link, folder, document, audit user)
│   └── mocks/            # Mocks of the domain interfaces for service tests
├── service/               # Service layer (business logic, NATS RPC handlers, event subscribers)
│   ├── project_service.go     # ProjectsService type, ServiceConfig, publishIndexer (background indexer publish)
│   ├── *_operations.go   # Per-resource business orchestration (project, link, folder, document)
│   ├── project_handlers.go    # Inbound NATS request/reply RPC handlers
│   ├── project_subscriber.go  # Inbound NATS event subscribers (settings updates, invite acceptance)
│   ├── document_subscriber.go # Inbound NATS event subscribers (document/link created notifications)
│   ├── converters.go     # Domain ↔ Goa ↔ pkg/events wire-type converters; ProjectProjection for multi-output fan-out
│   ├── global_grants.go  # Global team grants and the stages that withhold them
│   ├── user_profile.go   # Audit-user stamping and legacy-field normalization for created/updated by fields
│   ├── user_resolver.go  # UserResolver: centralised user identity lookup (JWT, auth service, fallback)
│   ├── notification_dispatcher.go # NotificationDispatcher: role-change email/invite orchestration
│   └── email/            # Email template rendering (one file per email type)
└── infrastructure/        # Infrastructure layer
    ├── auth/             # JWT authentication
    ├── fga/              # Inline FGA authorization check via fga-sync
    ├── log/              # Structured logging helpers (AppendCtx, InitStructureLogConfig)
    ├── middleware/        # HTTP middleware (auth, request ID, body limit, logger, route tagging)
    ├── opensearch/       # OpenSearch client used by project-cli
    └── nats/             # NATS infrastructure
        ├── repository.go             # NatsRepository type and the CAS-conflict helper
        ├── repository_<resource>.go  # One file per resource: project (base and settings), link, folder, document
        ├── repository_open.go        # Opens all KV buckets and the object store
        ├── kv_collection.go          # kvCollection[T]: shared get/list/put/update/delete for link, folder and document buckets
        ├── message.go                # MessageBuilder: indexer, FGA, event, email and invite messages
        ├── reply_collector.go        # CollectReplies: gathers every reply to a core-NATS request and flags disagreement (identity and FGA lookups)
        ├── tracing.go                # OTel helpers: requestWithSpan, newTracedMsg, recordSpanError
        ├── user_reader.go            # Auth-service lookups over NATS request/reply
        ├── client.go                 # NATS connection and JetStream setup
        └── mock.go                   # Interfaces and testify mocks for NATS types

pkg/                    # Shared packages across services
├── constants/          # Shared constants (NATS subjects, KV buckets and key formats, HTTP, access control)
├── env/                # Environment variable helpers (Get, GetBool, GetInt)
├── events/             # NATS event wire types consumed by other services
├── misc/               # Small generic helpers (StringPtr, BoolPtr, ValueOrZero)
├── struct/             # Struct reflection helpers (FieldByTag)
└── utils/              # OpenTelemetry SDK setup

docs/                   # Contract docs, service overview and the review knowledge base

scripts/                # One-off and operational programs and shell scripts (admin-delete-project, root-project-setup, load_mock_data, global-grant-backfill, marketing-ops-grant, root-team-tuple-cleanup, project-logo-file-conversion)
```

### Key Design Principles

1. **Database Independence**: Repository interfaces allow switching storage backends
2. **Testability**: Each layer can be tested in isolation using mocks
3. **Event-Driven**: All data changes trigger NATS messages for downstream services
4. **Separation of Concerns**: Clear boundaries between layers

## Development Workflow

### Prerequisites

```bash
# Install Go 1.27.5+
# Install Goa framework
go install goa.design/goa/v3/cmd/goa@v3.22.6

# Install linting tools
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
```

### Go version

This repo targets Go 1.27.x (currently 1.27.5, the latest patch). This
supersedes the Go version policy in the `lfx-megalinter` skill, which targets
the latest stable minor minus one: don't move `go.mod` back to Go 1.26. Take
every 1.27.x patch release, and update `go.mod`, this file, `DEVELOPMENT.md`
and the script READMEs together (`git grep -nE '1\.27\.[0-9]+'` finds them).
Release images are built with the `go.mod` version, since the ko build
workflows read it through `go-version-file: go.mod`.

MegaLinter (v10.2.0) runs Go 1.26.10 in its image, so
`.github/workflows/mega-linter.yml` sets `GOTOOLCHAIN: auto` to let its Go
linters download the `go.mod` toolchain. Its bundled golangci-lint 2.15.0 is
built with Go 1.27.0 and lints this module. osv-scanner's govulncheck call
analysis is built with Go 1.26 and cannot load it, so osv-scanner falls back
to matching vulnerabilities by version: any known vulnerability in a
dependency version fails the check, reachable or not. Moving to Go 1.28 needs
a MegaLinter release whose bundled golangci-lint is built with Go 1.28.

Check `git diff -- go.mod` after `go get -u` or `go mod tidy`: a dependency
whose own `go.mod` requires a newer Go can drag the `go` directive forward
with it. Revert or pin that dependency if it moves the directive past 1.27.

To find the latest patch release for the minor version pinned in `go.mod`:

```bash
MINOR=$(grep '^go ' go.mod | awk '{print $2}' | cut -d. -f1,2)
curl -s "https://go.dev/dl/?mode=json&include=all" \
  | jq -r --arg m "go${MINOR}." '.[].version | select(startswith($m))' \
  | sort -V | tail -1
```

### Common Development Tasks

#### 1. Generate API Code (REQUIRED after design changes)

```bash
make apigen
# or directly: goa gen github.com/linuxfoundation/lfx-v2-project-service/api/project/v1/design -o api/project/v1
```

#### 2. Build the Service

```bash
make build
```

#### 3. Run Tests

```bash
make test              # Run unit tests
make test-verbose      # Verbose output
make test-coverage     # Generate coverage report
```

#### 4. Run the Service Locally

```bash
# Basic run
make run

# With debug logging
make debug

# With custom flags (direct go run)
go run ./cmd/project-api -d -p 8080
```

#### 5. Lint and Format Code

```bash
make fmt    # Format code
make lint   # Run golangci-lint
make check  # Check format and lint without modifying
make vuln   # Scan called code for known vulnerabilities with govulncheck (manual; not part of check)
```

`.golangci.yml` runs the golangci-lint v2 defaults plus `errorlint`, `copyloopvar`, `usestdlibvars`, `sloglint`, `bodyclose`, `noctx`, `nilerr`, `misspell` and `nolintlint`. In practice: compare errors with `errors.Is`, give HTTP requests (including `httptest.NewRequestWithContext(t.Context(), ...)` in tests) a context, and do not mix key-value pairs with `slog.Attr` in one log call. Give every `//nolint` directive a reason; `nolintlint` reports one that no longer suppresses anything, but does not require the reason. golangci-lint caps repeated identical findings by default; run it with `--max-same-issues 0 --max-issues-per-linter 0` to see them all.

Not a review finding (2026-09-29): a bare "run `make fmt` / `make lint` / `make check` / `make build` / `make test` / `make apigen`" without a concrete violation is owned by CI and `/project-service-preflight`, so a code reviewer does not report it; see `docs/reviews/knowledge-base/known-false-positives.md` § "Run gofmt / golangci-lint / go vet".

## Pre-PR review

> **IMPORTANT — follow this exactly.** When the implementation is complete
> and committed and you are about to open a PR:
>
> 1. **Review once.** Load `/lfx-skills:lfx-pre-pr-review` with the Skill
>    tool and follow it: it tells you how to launch the reviewers. You run
>    **one** review round of the whole branch and land **all accepted
>    findings in exactly one fix commit** (none if there is nothing to fix).
>    Do not work from memory: **load the skill before launching the
>    reviewers**.
> 2. **Preflight.** Run the `Preflight` value below and make it pass. It is
>    deterministic checks, not a review: fix what it reports in its own
>    commit(s), as many as it takes, and rerun it — never the reviewers.
> 3. **Open the PR.** From then on there are **no local reviews of any
>    kind** — iterate only on the PR's bot and human feedback, still running
>    tests and checks. Where a `PR driver` is named below, load that skill and
>    follow it for that iteration instead of `/lfx-skills:lfx-pr-resolve`.

- KB review skill: `/project-service-learnings-reviewer`
- Preflight: `/project-service-pr-readiness origin/main`, then `/project-service-preflight origin/main --report-only`

## Post-PR review

Once the PR exists, never run a local review of any kind. PR iteration uses Copilot and every other configured GitHub code-review agent/bot.

1. After every push, wait for the configured GitHub reviewers to finish reviewing the current head, then enumerate every unresolved review thread. Collect compatible feedback into a batch rather than making one-comment-at-a-time commits.
2. Work in an isolated background task when safe so the developer can continue. Never allow two writers to edit the same worktree or race commits or pushes; otherwise handle the feedback synchronously.
3. Verify every finding against the current head, actual runtime/API contracts, repository guidance, and approved PR scope. Never assume a bot is correct and never silently ignore a finding.
4. For a genuine in-scope issue, make the smallest focused fix and validate it. Otherwise, tell the developer why and post an evidence-backed rebuttal. Escalate architecture, security, ownership, and excluded-surface questions instead of guessing.
5. Comment before resolving every thread. For a fix, cite the fix commit and validation evidence; for a rebuttal, give the reason and evidence. Every thread must end fixed-and-explained or rebutted-and-explained.
6. Group compatible fixes into one signed/DCO commit, push, wait for reviews on the new head, and repeat until no unresolved actionable threads remain and required checks are green.
7. Do not merge as part of this automated iteration. Merge only after a separate explicit human instruction.

## Update semantics (PUT, PATCH, ETag)

The platform policy for `PUT`, `PATCH` and ETag/`If-Match` is
[update-semantics-policy.md](https://github.com/linuxfoundation/lfx-skills/blob/main/skills/lfx-platform-architecture/references/update-semantics-policy.md).

Rule: A new or changed PUT or PATCH must state in its Goa description whether it is a full replace, a merge, or a targeted action (and describe a targeted action's actual effects), and must declare its If-Match behavior. New endpoints on v2-owned resources use 412 for a stale value and 428 for a missing one; an existing endpoint states the status codes it returns today (this service returns 409 for stale and 400 for missing, which is deliberate).

This repo's existing endpoints deliberately differ: a stale revision returns 409 and a missing `If-Match` returns 400. Do not change this here; it needs a versioned contract change.

The project base and settings `PUT`s take an API version (`v` query parameter). Version 1, the default, keeps the legacy behavior in which a few omitted fields keep their stored values (`industry`, `technology` and `technical_activity_type` on base; `mentorship_program_admins` and `formation_lead` on settings). Version 2 is a true full replace: every omitted writable field is cleared, with one exception: omitted `mentorship_program_admins` keeps the stored roster at every version (send an empty list to clear it), and a `GET` body can be sent back with one caveat on base: `GET` omits an empty `description` and a root project's `parent_uid`, but both are required on `PUT`, so send them as empty strings. The version branch lives in `isStrictReplace` in `internal/service/project_operations.go`; do not change what version 1 does.

## Code Generation (Goa Framework)

The service uses Goa v3 for API code generation. This is **critical** to understand:

1. **Design First**: API is defined in `api/project/v1/design/` files
2. **Generated Code**: Running `make apigen` generates to `api/project/v1/gen/`:
   - HTTP server/client code
   - Service interfaces
   - OpenAPI specifications
   - Type definitions
3. **Implementation**: You implement the generated interfaces in `cmd/project-api/service*.go` files

### Adding New Endpoints

1. Update `api/project/v1/design/project.go` with new method
2. Run `make apigen` (from repository root) to regenerate code
3. Implement the Goa endpoint adapter in `cmd/project-api/service_endpoint_*.go` (translation only); put business logic in `internal/service/*_operations.go`
4. Add tests alongside the implementation (`internal/service/*_operations_test.go` and the adapter test)
5. Update Heimdall ruleset in `charts/*/templates/ruleset.yaml`

## NATS Messaging Patterns

The service uses NATS for:

1. **Storage**: Key-Value stores for project data
2. **Events**: Publishing events on data changes
3. **RPC**: Handling requests from other services

### Key-Value Stores

- `projects`: Base project information
- `project-settings`: Project settings (separated for access control)
- `project-links`: Project link records
- `project-folders`: Project folder records
- `project-documents-metadata`: Project document metadata
- `project-documents`: Project document binaries (NATS object store)

All bucket names live as constants in `pkg/constants/nats.go`. The index and reservation keys that sit next to the records (`slug/<slug>`, `lookup/...`) are documented in [docs/service-overview.md](docs/service-overview.md#kv-layout).

### API Endpoints and Message Subjects

Complete API endpoint documentation and NATS message handlers are now documented in README.md.

There are two distinct NATS patterns in this service — both use `QueueSubscribe` but for different purposes:

**Request/reply RPC** (`internal/service/project_handlers.go`): another service sends a request and blocks waiting for a response. The handler calls `msg.Respond(data)` to return data to the caller.

**Event subscriptions** (`internal/service/project_subscriber.go` and `internal/service/document_subscriber.go`): the service reacts to events that were already published (including by itself). No caller is waiting — the handler is fire-and-forget and never calls `msg.Respond`.

```go
// Inbound RPC — request/reply, caller blocks waiting for response
"lfx.projects-api.get_name"            // Get project name by UID
"lfx.projects-api.get_slug"            // Get project slug by UID
"lfx.projects-api.get_logo"            // Get project logo URL by UID
"lfx.projects-api.get_writers"         // Get project writers by UID
"lfx.projects-api.get_settings"        // Get project writers, auditors and announcement date by UID
"lfx.projects-api.list_projects"       // List projects by stage and/or by UID (union of both filters)
"lfx.projects-api.slug_to_uid"         // Convert slug to UID
"lfx.projects-api.get_parent_uid"      // Get parent project UID

// Inbound events — fire-and-forget, no reply expected
"lfx.projects-api.project_settings.updated" // Self-published; sends role notification emails / invites on member changes
"lfx.invite-service.invite_accepted"   // From invite-service (enriched event); promotes matching email-only users to LFID across all projects
"lfx.projects-api.project_document.created" // Self-published; emails project writers/auditors about the new document
"lfx.projects-api.project_link.created"     // Self-published; emails project writers/auditors about the new link

// Outbound events (published by this service)
"lfx.index.project"                    // Project created/updated/deleted for indexing
"lfx.index.project_settings"           // Settings created/updated/deleted for indexing
"lfx.index.project_link"               // Link created/deleted for indexing
"lfx.index.project_folder"             // Folder created/deleted for indexing
"lfx.index.project_document"           // Document created/deleted for indexing
"lfx.projects-api.project_settings.updated" // Settings changed (before/after snapshot)
"lfx.projects-api.project_document.created" // File document uploaded (events.ProjectDocumentCreatedMessage)
"lfx.projects-api.project_link.created"     // Link added (events.ProjectLinkCreatedMessage)
"lfx.fga-sync.update_access"           // Generic FGA access control updates
"lfx.fga-sync.delete_access"           // Generic FGA access control deletion

// Outbound request/reply (published by this service, awaits a response)
"lfx.email-service.send_email"         // Request to email service for role notifications
"lfx.invite-service.send_invite"       // Request to invite service for non-LFID users
"lfx.access_check.request"             // FGA relation check to fga-sync; fired on parent change in UpdateProjectBase
```

### FGA Sync Message Format

The service uses the generic FGA sync handlers for access control. All messages use the `GenericFGAMessage` envelope:

```go
// Update access control (full sync) — fgatypes.GenericAccessData
GenericFGAMessage{
    ObjectType: "project",
    Operation: "update_access",
    Data: GenericAccessData{
        UID: "project-uid",
        Public: true,
        Relations: map[string][]string{
            "writer": []string{"username1", "username2"},
            "auditor": []string{"username3"},
            "meeting_coordinator": []string{"username4"},
            "executive_director": []string{"username5"},
        },
        References: map[string][]string{
            "parent": []string{"project:parent-uid"},
            "global_owner": []string{"team:formation#member", "team:product-support#member"},
            "global_writer": []string{"team:global-project-writers#member"},
            "global_auditor": []string{"team:lf-staff#member", "team:global-project-auditors#member"},
            "global_marketing_ops": []string{"team:marketing-ops#member"},
        },
    },
}

// Delete all access control — fgatypes.GenericDeleteData
GenericFGAMessage{
    ObjectType: "project",
    Operation: "delete_access",
    Data: GenericDeleteData{
        UID: "project-uid",
    },
}
```

**Key Points:**

- Relations map user roles to usernames (e.g., `"writer": ["user1", "user2"]`)
- References map object relationships with formatted UIDs (e.g., `"parent": ["project:parent-uid"]`)
- Global team grants travel as `team:<name>#member` references; a `Prospect` or `Formation - Confidential` project sends only `global_owner`, which withdraws the other three tuples; withholding `global_marketing_ops` removes campaign management once the legacy `marketing_ops` relation is removed, but never marketing read, which inherits from ancestors (see [docs/fga-contract.md](docs/fga-contract.md))
- Update operations are full sync - any relations not included will be removed
- Delete operations remove all access control tuples for the resource

## Testing Patterns

### Unit Tests

- Mock all external dependencies (repository, message builder)
- Test each layer in isolation
- Use table-driven tests for comprehensive coverage
- Write one function tests containing multiple test cases that focus on a single function
- Focus on testing exported functions of packages
- Unit tests should be alongside the implementation code with the same file name with a suffix of `*_test.go`
- **IMPORTANT**: Each function should have exactly ONE corresponding test function (e.g., `SendIndexProject` → `TestMessageBuilder_SendIndexProject`) which can have multiple tests cases within it.
- Add test cases within existing test functions if the function you are trying to test already has one rather than creating new test functions
- The NATS repository has one implementation and one test file per resource (`repository_project.go`/`_test.go`, then link, folder, document). Fixtures shared across them (`mustMarshal`, `forwardedRevision`, the list and update case helpers) live in `repository_test.go`; `kv_collection.go` has its own `kv_collection_test.go`

### Example Test Structure

```go
func TestEndpoint(t *testing.T) {
    tests := []struct {
        name       string
        payload    *projsvc.Payload
        setupMocks func(*domain.MockRepo, *domain.MockMsg)
        wantErr    bool
    }{
        // Test cases
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            api, mockRepo, mockMsg := setupAPI()
            tt.setupMocks(mockRepo, mockMsg)
            // Test logic
        })
    }
}
```

## Environment Variables

| Variable | Description | Default | Required |
|----------|-------------|---------|----------|
| `PORT` | HTTP listen port | 8080 | No |
| `NATS_URL` | NATS server URL | nats://localhost:4222 | No |
| `LOG_LEVEL` | Log level | info | No |
| `JWKS_URL` | JWT verification endpoint | - | No |
| `AUDIENCE` | JWT audience | lfx-v2-project-service | No |
| `JWT_AUTH_DISABLED_MOCK_LOCAL_PRINCIPAL` | Mock auth for local dev | - | No |
| `SKIP_ETAG_VALIDATION` | Skip If-Match/ETag revision enforcement on writes (`true` to skip; local dev only) | false | No |
| `LFX_ENVIRONMENT` | Deployment environment (`prod`/`production`, `staging`/`stg`/`stage`, `dev`/`development`); drives the default self-serve base URL when `LFX_SELF_SERVE_BASE_URL` is empty; defaults to prod when unset | - | No |
| `LFX_SELF_SERVE_BASE_URL` | Base URL for project links in notification emails; takes precedence over `LFX_ENVIRONMENT` | derived from `LFX_ENVIRONMENT` (prod when unset) | No |
| `EMAILS_ENABLED` | Gate for outbound role-notification emails to LFID users (`true` to enable) | false | No |
| `INVITES_ENABLED` | Gate for outbound invite requests to non-LFID users (`true` to enable) | false | No |
| `FGA_ENABLED` | Enable inline FGA parent-change authorization checks via fga-sync (`true` to enable); mirrors `openfga.enabled` in the Helm chart. When false, `FGAChecker` is nil and parent changes are not checked by the service (Heimdall still enforces project-level writer) | false | No |
| `LOG_ADD_SOURCE` | Add the source file and line to every log record (`true`, `t` or `1` to enable) | false | No |
| `KO_DATA_PATH` | Directory the OpenAPI spec files are served from; `ko` sets it in the container image | `./api/project/v1/gen/http/` | No |
| `OTEL_*` | OpenTelemetry SDK settings read by `OTelConfigFromEnv` in `pkg/utils/otel.go`: `OTEL_SERVICE_NAME` (default `lfx-v2-project-service`), `OTEL_SERVICE_VERSION`, `OTEL_EXPORTER_OTLP_PROTOCOL` (default `grpc`), `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_INSECURE`, `OTEL_TRACES_EXPORTER`, `OTEL_METRICS_EXPORTER` and `OTEL_LOGS_EXPORTER` (all default `none`), `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG`, `OTEL_PROPAGATORS` (default `tracecontext,baggage`) | see description | No |
| `ARCHIVED_DISSOLUTION_DATE_REQUIRED_FROM` | **Temporary** waiver (LFXV2-1733) of the "Archived requires `entity_dissolution_date`" rule, so legacy v1 archived projects can be imported. `YYYY-MM-DD` (UTC): before this date, **creating** an Archived project without a dissolution date, or a project missing the stage-gated required legal entity fields (entity type, parents, name, formation date), is allowed and logged at Warn (updates of existing projects always enforce the rules); on and after it the rule is enforced again, so the waiver ends by itself without a code change. An invalid value is logged at startup and enforces the rule. Helm: `app.archivedDissolutionDateRequiredFrom` | empty (rule enforced) | No |
| `LF_PROJECTS_LEGAL_PARENT_UID` | UID of the LF Projects, LLC project, a designated legal parent of a Series LLC. When empty the service finds it by slug `lfprojects`. Helm: `app.lfProjectsLegalParentUID` | empty (lookup by slug) | No |
| `JDF_PROJECTS_LEGAL_PARENT_UID` | UID of the JDF Projects LLC project, a designated legal parent of a Series LLC. When empty the service finds it by slug `jdf-llc`. Helm: `app.jdfProjectsLegalParentUID` | empty (lookup by slug) | No |

The `project-cli` binary has its own variables (`OPENSEARCH_URL`, `OPENFGA_API_URL`, `OPENFGA_STORE_ID`, `NATS_BUCKETS`, `JOB_RUN_ID` and per-command ones). They are documented in [cmd/project-cli/README.md](cmd/project-cli/README.md).

## Authorization (OpenFGA)

When deployed, the service uses OpenFGA for authorization:

- **GET /projects** - Denied in deployed environments (local development only)
- **POST /projects** - Requires `writer` (not `writer_guard`) on parent (if specified): `global_writer` does not cascade, so a global-only writer could otherwise create a child project it cannot read
- **GET /projects/:id** - Requires `viewer` on project
- **GET /projects/:id/settings** - Requires `auditor_guard` on project
- **PUT /projects/:id** - Requires `writer_guard` on project; when `parent_uid` changes, also requires `writer_guard` on both the old parent (detach) and new parent (attach)
- **PUT /projects/:id/settings** - Requires `writer_guard` on project
- **DELETE /projects/:id** - Requires `owner` on project

## Local Development Setup

There are two main development setup options documented in DEVELOPMENT.md:

### Option A: Full Platform Setup

For integration testing with complete LFX stack:

- Install lfx-platform Helm chart (includes NATS, Heimdall, OpenFGA, Authelia, Traefik)
- Use `make helm-install-local` with values.local.yaml
- Full authentication and authorization enabled

### Option B: Minimal Setup

For rapid development:

```bash
# Just run NATS locally
docker run -d -p 4222:4222 nats:latest -js

# Create KV stores
nats kv add projects --history=20 --storage=file
nats kv add project-settings --history=20 --storage=file

# Run service with mock auth
export NATS_URL=nats://localhost:4222
export JWT_AUTH_DISABLED_MOCK_LOCAL_PRINCIPAL=test-user
make run
```

**Security Note**: Option B bypasses all authentication/authorization - only for local development.

### New Helm Commands

- `make helm-install-local`: Install with local values
- `make helm-restart`: Restart deployment pod
- `make docker-build`: Build Docker image

## Docker Build

```bash
# Build from repository root
docker build -t lfx-v2-project-service:latest .

# The Dockerfile uses:
# - Chainguard Go image for building
# - Chainguard static image for runtime (distroless)
# - Multi-stage build for minimal image size
```

## Kubernetes Deployment

```bash
# Install Helm chart
helm install lfx-v2-project-service ./charts/lfx-v2-project-service/ -n lfx

# Update deployment
helm upgrade lfx-v2-project-service ./charts/lfx-v2-project-service/ -n lfx

# View generated manifests
helm template lfx-v2-project-service ./charts/lfx-v2-project-service/ -n lfx
```

### Helm Configuration

- OpenFGA can be disabled for local development
- NATS KV buckets are created automatically
- Heimdall middleware handles JWT validation
- Traefik IngressRoute for HTTP routing

## CI/CD Pipeline

GitHub Actions workflows:

- **mega-linter.yml**: Comprehensive linting (Go, YAML, Docker, etc.)
- **project-api-build.yml**: Build and test on PRs
- **license-header-check.yml**: Ensure proper licensing

### PR Checks

1. Generate API code
2. Build binary
3. Run unit tests
4. Lint with MegaLinter

## Common Pitfalls and Solutions

### 1. Forgetting to Generate Code

**Problem**: Changes to design files not reflected in implementation
**Solution**: Always run `make apigen` after modifying design files

### 2. ETag Handling

**Problem**: Concurrent updates without proper ETag validation
**Solution**: Always include If-Match header in PUT/DELETE requests (server responds with ETag header on GET request)

### 3. NATS Connection

**Problem**: Service fails to start due to NATS connection
**Solution**: Ensure NATS is running and NATS_URL is correct

### 4. Slug Validation

**Problem**: Invalid slug format causes API errors
**Solution**: Slugs must match `^[a-z0-9][a-z0-9_\-]*[a-z0-9]$`

### 5. Parent Project Validation

**Problem**: Creating projects with invalid parent_uid
**Solution**: parent_uid must be empty string or valid UUID

## Mock Data Loading

Use the provided script to load test data:

```bash
cd scripts/load_mock_data
go run main.go -bearer-token "your-token" -num-projects 10
```

## Key Implementation Details

### 1. Project Data Split

Projects are split into two parts for access control:

- **Base**: Core project info (stored in `projects` KV)
- **Settings**: Sensitive settings (stored in `project-settings` KV)

### 2. Message Publishing

Every data modification publishes NATS messages:

- Index messages for search service
- Access control updates for authorization service

### 3. NATS Event Wire Types (`pkg/events/`)

NATS message payload types that other services consume belong in `pkg/events/`, **not** `internal/`. This lets downstream services (e.g., `lfx-v2-invite-service`) import the canonical struct definitions directly.

- Domain types in `internal/domain/models/` may differ from wire types and can evolve independently.
- Explicit converter functions in `internal/service/converters.go` map from domain → event type before publishing.
- Example: `DomainSettingsToEvent(*models.ProjectSettings) events.ProjectSettings`
- When a single `(base, settings)` domain pair needs to produce multiple output shapes, construct a `ProjectProjection` via `NewProjectProjection(base, settings)` and call the appropriate methods (`ToFull`, `ToFGAMessage`, `ToEventSettings`, etc.) rather than forwarding the pair to each standalone converter independently.

**Rule:** if a struct appears in a NATS message payload, it belongs in `pkg/events/`, not `internal/`.

### 4. Request Context

Important context values:

- `request-id`: Unique request identifier
- `authorization`: JWT token from header

`If-Match` is not carried in context: generated Goa decoders place it on payload fields such as `payload.IfMatch`, and the `ETag` response header comes from the `Etag` field of the endpoint result.

### 5. Error Handling

Domain errors are named sentinels in `internal/domain/errors.go`, mapped to HTTP status codes by `handleError` in `cmd/project-api/service_endpoint.go`:

- `ErrProjectNotFound` / `ErrDocumentNotFound` / `ErrLinkNotFound` / `ErrFolderNotFound` → 404
- `ErrProjectSlugExists` / `ErrRevisionMismatch` / `ErrDocumentNameExists` / `ErrFolderNameExists` / `ErrFolderNotEmpty` → 409
- `ErrValidationFailed` / `ErrInvalidParentProject` / `ErrInvalidContentType` / `ErrFileTooLarge` / `ErrCannotDeleteNonCrowdfundingProject` → 400
- `ErrForbidden` → 403
- `ErrInternal` / `ErrUnmarshal` → 500
- `ErrServiceUnavailable` → 503

### 6. Service Modules — use these, do not duplicate

The `internal/service/` layer contains three focused modules extracted to avoid duplication. **Always reach for these before adding new logic inline.**

| Module | File | Purpose | How to use |
|---|---|---|---|
| `UserResolver` | `user_resolver.go` | Centralised user identity lookup: resolves display names from JWT, auth service, or falls back gracefully | Call `s.Resolver.ResolveDisplayName(ctx, events.Actor{Username: username})` or `s.Resolver.ResolveRequestingUser(ctx)` — never inline the auth-service lookup |
| `NotificationDispatcher` | `notification_dispatcher.go` | Orchestrates role-change emails and invite requests for LFID and non-LFID users, respects `EmailsEnabled`/`InvitesEnabled` feature flags | Call `s.Dispatcher.Dispatch(ctx, projectUID, name, url, actor, changes)` from `HandleProjectSettingsUpdated` — never add notification logic to subscribers or operations directly |
| `ProjectProjection` | `converters.go` | Bundles a `(base, settings)` domain pair and exposes typed output methods for each target type universe | Call `NewProjectProjection(base, settings)` once then `.ToFull()`, `.ToFGAMessage()`, `.ToEventSettings()`, etc. — never forward the same pair to multiple standalone converters |

**`resolveRevision` pattern** (`project_operations.go`): write operations (update, delete) must resolve the resource revision either from an `If-Match` header or by fetching it from the repository. Use the `s.resolveRevision(ctx, ifMatch, fetchFn)` helper — do not duplicate the `SkipEtagValidation` branching inline.

## Debugging Tips

1. **Enable Debug Logging**: Run with `-d` flag or set `LOG_LEVEL=debug`
2. **Check NATS Messages**: Use `nats sub "lfx.>"` to monitor all messages
3. **Verify KV Data**: Use `nats kv get projects <uid>` to check stored data
4. **HTTP Traces**: Middleware logs all requests with timing
5. **Generated Code**: Check `api/project/v1/gen/` directory for Goa-generated interfaces

## Documentation Structure

The project has a clear documentation hierarchy:

- **README.md**: Project overview, quick start, API endpoints, deployment setup
- **DEVELOPMENT.md**: Comprehensive developer guide with build/test/deploy workflows
- **AGENTS.md**: AI assistant instructions and technical details (this file)
- **docs/service-overview.md**: What the service manages, project rules, KV key layout, how a write travels, repair tools
- **docs/indexer-contract.md** and **docs/fga-contract.md**: Messages sent to the indexer and to fga-sync
- **docs/lfid-invite-flow.md**: Role-change emails and invites for users without an LFID
- **cmd/project-cli/README.md**: Operational repair and inspection commands and their environment variables

Key documentation patterns:

- README focuses on getting the service running quickly
- DEVELOPMENT.md covers the full development workflow
- Avoid duplicating content between files - use cross-references instead

## Contributing Guidelines

1. **Design First**: Update Goa design files before implementation
2. **Test Coverage**: Write comprehensive unit tests
3. **Mock External Deps**: Use mocks for repository and message builder
4. **Follow Clean Architecture**: Respect layer boundaries
5. **Update Docs**: Keep documentation current and avoid duplication
6. **Lint Clean**: Ensure `make check` passes

## Resources

- [Goa Framework Docs](https://goa.design/docs/)
- [NATS JetStream Docs](https://docs.nats.io/jetstream)
- [OpenFGA Docs](https://openfga.dev/docs)
- [Clean Architecture](https://blog.cleancoder.com/uncle-bob/2012/08/13/the-clean-architecture.html)
