# Indexer Contract — Project Service

This document is the authoritative reference for all data the project service sends to the indexer service, which makes resources searchable via the [query service](https://github.com/linuxfoundation/lfx-v2-query-service).

**Update this document in the same PR as any change to indexer message construction.**

---

## Delivery and Acknowledgement

Indexer messages are always published **fire-and-forget** via `conn.Publish`.
No request/reply handshake is attempted, so a successful write does not mean the
index is up to date. `X-Sync` is accepted for backward compatibility but has no
effect. Project create, update, and delete, and project formation updates, wait
for the publish call and return an internal error if it fails; link, folder, and
document writes publish from a background goroutine and only log publish errors.

**Why:** `lfx-v2-indexer-service#68` migrated the indexer from core NATS
`QueueSubscribeWithReply` to a JetStream durable consumer. Under JetStream with
`AckExplicitPolicy`, `msg.Ack()` sends to the internal `$JS.ACK...` address —
not the original publisher reply inbox — so `conn.RequestMsgWithContext` callers
would receive a JetStream `PubAck` JSON response (not `"OK"`) and fail.

Delivery guarantees are provided by the JetStream stream on the indexer side.
The stream uses a `limits` retention policy (time- and size-based), so messages
are retained up to 24 h or 10 GiB — whichever is reached first — regardless of
ACK state. The consumer is configured with `MaxDeliver: 5` and `AckWait: 30s`,
so a persistently failing message is given up after approximately 5 redelivery
attempts (~2.5 min of NAK backoff), not after the full stream age limit.

Errors and logs do not include the raw message payload.

---

## Resource Types

- [Project](#project)
- [Project Settings](#project-settings)
- [Project Formation](#project-formation)
- [Project Link](#project-link)
- [Project Folder](#project-folder)
- [Project Document](#project-document)

Project, project-settings and project-formation delete messages send only the deleted UID. Link,
folder, and document delete messages include `IndexingConfig` with the owning
project access metadata so the indexer can retain the same access fields on the
delete record.

Every `IndexingConfig` value for every resource type is sent as a concrete
value; the service does not rely on the indexer's `{{ }}` template expansion.
Deploy prerequisite: this requires the indexer change that stops template
errors in search fields from failing a message
(linuxfoundation/lfx-v2-indexer-service#87). On an older indexer, a name such
as `{{ uid.x }}` rejects the whole message and freezes the project's search
document.

Until the indexer removes expansion
(linuxfoundation/lfx-v2-indexer-service#89), a `{{ ... }}` typed into a name,
description, or mission statement is still expanded or blanked by the indexer
in `sort_name`, `name_and_aliases`, `fulltext`, and `tags`, and a typed `\{{`
loses its backslash; `data` keeps the literal text. After expansion is
removed, repair any affected documents with
`project-cli sync reindex-projects --all --update` (projects, settings and
formation records) and
`project-cli sync document-audit-users --reindex-only --update` (links,
folders, and documents).

---

## Project

**Object type:** `project`

**NATS subject:** `lfx.index.project`

**Source struct:** `internal/domain/models/project.go` — `ProjectBase`

**Indexed on:** create, update, delete of a project. Also republished (as `ActionCreated`
or `ActionUpdated`) by `project-cli sync reindex-projects` to repair a project missing from
the search index, or — with `--force` — to repair a project whose document already exists
but has stale or incorrect fields — see `cmd/project-cli/README.md`.

### Data Schema

These fields are indexed and queryable via `filters` or `cel_filter` in the query service.

| Field | Type | Description |
|---|---|---|
| `uid` | string | Project unique identifier |
| `slug` | string | URL-safe project identifier |
| `name` | string | Project name |
| `description` | string (optional) | Project description |
| `public` | bool | The stored public flag. A `Prospect` or `Formation - Confidential` project is not publicly visible whatever it says (see the indexing config below) |
| `is_foundation` | bool | Whether the project is a foundation |
| `parent_uid` | string (optional) | UID of the parent project (if nested) |
| `stage` | string (optional) | Project lifecycle stage |
| `category` | string (optional) | Project category |
| `legal_entity_type` | string (optional) | Legal entity type |
| `legal_entity_name` | string (optional) | Legal entity name |
| `legal_parent_uid` | string (optional) | UID of the legal parent entity |
| `funding` | string (optional) | Legacy funding value |
| `funding_model` | []string (optional) | Funding model types |
| `industry` | []string (optional) | Industry sectors (v1 `Industry` / `industry__c`) |
| `technology` | []string (optional) | Technology sectors (v1 `Technology` / `technology__c`) |
| `technical_activity_type` | []string (optional) | Technical activity types (v1 `TechActivityType` / `technical_activity_type__c`) |
| `entity_dissolution_date` | timestamp (optional) | Date the legal entity was dissolved |
| `entity_formation_document_url` | string (optional) | URL to the formation document |
| `formation_date` | timestamp (optional) | Date the project was formed |
| `autojoin_enabled` | bool | Whether auto-join is enabled |
| `charter_url` | string (optional) | URL to the project charter |
| `logo_url` | string (optional) | URL to the project logo |
| `website_url` | string (optional) | Project website URL |
| `repository_url` | string (optional) | Project repository URL |
| `contact_email` | string (optional) | Project contact email address |
| `created_at` | timestamp (optional) | Creation time (RFC3339); null if not yet set |
| `updated_at` | timestamp (optional) | Last update time (RFC3339); null if not yet set |

### Tags

| Tag Format | Example | Purpose |
|---|---|---|
| `project_slug:{value}` | `project_slug:kubernetes` | Find projects by slug |

> The `project_slug` tag is only emitted when `slug` is non-empty.

### Access Control (IndexingConfig)

| Field | Value |
|---|---|
| `access_check_object` | `project:{uid}` |
| `access_check_relation` | `viewer` |
| `history_check_object` | `project:{uid}` |
| `history_check_relation` | `writer_guard` |

### Search Behavior

| Field | Value |
|---|---|
| `fulltext` | `name`, `slug`, `description` (non-empty values only) |
| `name_and_aliases` | `name`, `slug` (non-empty values only) |
| `sort_name` | `name` |
| `public` | `project.public`, but always `false` when the stage is `Prospect` or `Formation - Confidential`; `data.public` still carries the stored value |

### Parent References

| Ref | Condition |
|---|---|
| `project:{parent_uid}` | Only when `parent_uid` is set |

---

## Project Settings

**Object type:** `project_settings`

**NATS subject:** `lfx.index.project_settings`

**Source struct:** `internal/domain/models/project.go` — `ProjectSettings`

**Indexed on:** create, update, delete of project settings. Settings share the same UID as their parent project. Also republished (as `ActionCreated` or `ActionUpdated`) by `project-cli sync reindex-projects` to repair settings missing from the search index, or — with `--force` — to repair settings whose document already exists but has stale or incorrect fields — see `cmd/project-cli/README.md`.

### Data Schema

| Field | Type | Description |
|---|---|---|
| `uid` | string | Project UID (same as the parent project) |
| `mission_statement` | string (optional) | Project mission statement |
| `announcement_date` | timestamp (optional) | Project announcement date (RFC3339) |
| `auditors` | []object | Users with audit access. Each object has `avatar` (string), `email` (string), `name` (string), `username` (string — LFX username), and optionally `invite` (object — see [Invite Object](#invite-object)) when the user has no LFID yet |
| `writers` | []object | Users with write access. Each object has `avatar` (string), `email` (string), `name` (string), `username` (string — LFX username), and optionally `invite` (object — see [Invite Object](#invite-object)) when the user has no LFID yet |
| `meeting_coordinators` | []object | Users with meeting coordinator access. Each object has `avatar` (string), `email` (string), `name` (string), `username` (string — LFX username), and optionally `invite` (object — see [Invite Object](#invite-object)) when the user has no LFID yet |
| `mentorship_program_admins` | []object | Users with mentorship program admin access. Each object has `avatar` (string), `email` (string), `name` (string), `username` (string — LFX username), and optionally `invite` (object — see [Invite Object](#invite-object)) when the user has no LFID yet |
| `executive_director` | object (optional) | Executive director user. Object has `avatar` (string), `email` (string), `name` (string), `username` (string — LFX username) |
| `program_manager` | object (optional) | Program manager user. Object has `avatar` (string), `email` (string), `name` (string), `username` (string — LFX username) |
| `opportunity_owner` | object (optional) | Opportunity owner user. Object has `avatar` (string), `email` (string), `name` (string), `username` (string — LFX username) |
| `formation_lead` | object (optional) | v1 Formation Lead contact. Object has `name`, `email`, and `avatar` strings; no LFX username or FGA relation. |
| `formation_committee_uid` | string (optional) | UID of the project's formation committee; omitted when not set |
| `formation_mailing_list_uid` | string (optional) | UID of the project's formation mailing list; a UUID, or the numeric Groups.io id of a list synced from v1; omitted when not set |
| `created_at` | timestamp (optional) | Creation time (RFC3339); null if not yet set |
| `updated_at` | timestamp (optional) | Last update time (RFC3339); null if not yet set |

#### Invite Object

A legacy nested `invite` object may appear on a user in `writers`, `auditors`, `meeting_coordinators`, or `mentorship_program_admins` who has no LFID yet (their `username` is empty). The service no longer writes this object when sending invites (acceptance events are now routed by recipient email, not stored invite UID — see `docs/lfid-invite-flow.md`), but existing records may still carry it: it survives PUT round-trips and is cleared, with `username` populated, when the user accepts their invite.

| Field | Type | Description |
|---|---|---|
| `uid` | string | Invite UID returned by the invite service |
| `email` | string | Email address the invite was delivered to |
| `expires_at` | timestamp (optional) | Invite expiry time (RFC3339); absent if the invite service did not return an expiry |

### Tags

| Tag Format | Example | Purpose |
|---|---|---|
| `{uid}` | `cbef1ed5-17dc-4a50-84e2-6cddd70f6878` | Direct lookup by UID |
| `{mission_statement}` | `Advancing open source...` | Lookup by mission statement text |

> Tags are only emitted when the corresponding field is non-empty.

### Access Control (IndexingConfig)

| Field | Value |
|---|---|
| `access_check_object` | `project:{project_uid}` (the parent project UID, not the settings UID) |
| `access_check_relation` | `auditor_guard` |
| `history_check_object` | `project:{project_uid}` (the parent project UID, not the settings UID) |
| `history_check_relation` | `writer_guard` |

### Search Behavior

| Field | Value |
|---|---|
| `fulltext` | _(none)_ |
| `name_and_aliases` | _(none)_ |
| `sort_name` | _(none)_ |
| `public` | _(not set)_ |

### Parent References

| Ref | Condition |
|---|---|
| `project:{uid}` | Always set (when `uid` is non-empty) |

---

## Project Formation

**Object type:** `project_formation`

**NATS subject:** `lfx.index.project_formation`

**Source struct:** `internal/domain/models/project_formation.go` — `ProjectFormation`

**Indexed on:** create and update of the project formation record, and delete when the project is deleted and had a record. Also republished (as `ActionCreated` or `ActionUpdated`) by `project-cli sync reindex-projects` to repair a record missing from the search index, or with `--all` or `--force` to refresh one. The record shares the UID of its parent project and is created on the first `PUT /projects/{uid}/formation`, so a project that has never had one has no document.

### Data Schema

| Field | Type | Description |
|---|---|---|
| `uid` | string | Project UID (same as the parent project) |
| `software_license` | string (optional) | The project's software license |
| `specification_license` | string (optional) | The project's specification (patent) license |
| `documentation_license` | string (optional) | The project's documentation license |
| `data_license` | string (optional) | The project's data license |
| `contribution_agreement_needed` | string (optional) | `Yes`, `No` or `Not Defined` |
| `contribution_agreement_url` | string (optional) | URL of the contribution agreement |
| `governance_document_url` | string (optional) | URL of the governance document |
| `has_repositories` | boolean | Whether the project has source repositories. The indexed document carries `true` when the stored value is unset (unset means true) so exact-value filters match; the stored record and the API keep it unset |
| `created_at` | timestamp (optional) | Creation time (RFC3339) |
| `updated_at` | timestamp (optional) | Last update time (RFC3339) |

### Tags

| Tag Format | Example | Purpose |
|---|---|---|
| `{uid}` | `cbef1ed5-17dc-4a50-84e2-6cddd70f6878` | Direct lookup by UID |

### Access Control (IndexingConfig)

| Field | Value |
|---|---|
| `access_check_object` | `project:{project_uid}` (the parent project UID, not the formation record UID) |
| `access_check_relation` | `auditor_guard` |
| `history_check_object` | `project:{project_uid}` (the parent project UID, not the formation record UID) |
| `history_check_relation` | `owner` |

### Search Behavior

| Field | Value |
|---|---|
| `fulltext` | _(none)_ |
| `name_and_aliases` | _(none)_ |
| `sort_name` | _(none)_ |
| `public` | _(not set)_ |

### Parent References

| Ref | Condition |
|---|---|
| `project:{uid}` | Always set (when `uid` is non-empty) |

---

## Project Link

**Object type:** `project_link`

**NATS subject:** `lfx.index.project_link`

**Source struct:** `internal/domain/models/link.go` — `ProjectLinkIndexData`, built by `ProjectLink.IndexData()`

**Indexed on:** create, update, delete of a project link.

### Data Schema

| Field | Type | Description |
|---|---|---|
| `uid` | string | Link unique identifier |
| `project_uid` | string | UID of the owning project |
| `folder_uid` | string (optional) | UID of the folder this link belongs to |
| `name` | string | Display name of the link |
| `url` | string | Target URL |
| `description` | string (optional) | Link description |
| `created_by` | object (optional) | User who created the link. Object has `avatar` (string), `name` (string), `username` (string — LFX username). It never carries `email`: the record is readable at `viewer`, and only auditors may see a writer's email |
| `updated_by` | object (optional) | User who last updated the link. Same shape as `created_by`; identical to `created_by` on create |
| `created_at` | timestamp | Creation time (RFC3339) |
| `updated_at` | timestamp | Last update time (RFC3339) |

### Tags

| Tag Format | Example | Purpose |
|---|---|---|
| `{uid}` | `abc-123` | Direct lookup by UID |
| `project_link_uid:{uid}` | `project_link_uid:abc-123` | Find links by UID |
| `project_uid:{project_uid}` | `project_uid:proj-456` | Find all links for a project |
| `folder_uid:{folder_uid}` | `folder_uid:folder-789` | Find all links in a folder |
| `uploaded_by:{username}` | `uploaded_by:alice` | Filter links by creator (username from `created_by.username`) |

> `folder_uid` tag is only emitted when `folder_uid` is set and non-empty. `uploaded_by` is only emitted when `created_by.username` is non-empty.

### Access Control (IndexingConfig)

| Field | Value |
|---|---|
| `access_check_object` | `project:{project_uid}` |
| `access_check_relation` | `viewer` |
| `history_check_object` | `project:{project_uid}` |
| `history_check_relation` | `auditor_guard` |

### Search Behavior

| Field | Value |
|---|---|
| `sort_name` | `name` |
| `fulltext` | _(none)_ |
| `public` | _(not set)_ |

### Parent References

| Ref | Condition |
|---|---|
| `project:{project_uid}` | Always set |

---

## Project Folder

**Object type:** `project_folder`

**NATS subject:** `lfx.index.project_folder`

**Source struct:** `internal/domain/models/folder.go` — `ProjectFolderIndexData`, built by `ProjectFolder.IndexData()`

**Indexed on:** create, update (rename), delete of a project folder.

### Data Schema

| Field | Type | Description |
|---|---|---|
| `uid` | string | Folder unique identifier |
| `project_uid` | string | UID of the owning project |
| `name` | string | Display name of the folder (unique per project) |
| `created_by` | object (optional) | User who created the folder. Object has `avatar` (string), `name` (string), `username` (string — LFX username). It never carries `email`: the record is readable at `viewer`, and only auditors may see a writer's email |
| `updated_by` | object (optional) | User who last updated the folder. Same shape as `created_by`; identical to `created_by` on create |
| `created_at` | timestamp | Creation time (RFC3339) |
| `updated_at` | timestamp | Last update time (RFC3339) |

### Tags

| Tag Format | Example | Purpose |
|---|---|---|
| `{uid}` | `folder-123` | Direct lookup by UID |
| `project_folder_uid:{uid}` | `project_folder_uid:folder-123` | Find folders by UID |
| `project_uid:{project_uid}` | `project_uid:proj-456` | Find all folders for a project |
| `uploaded_by:{username}` | `uploaded_by:alice` | Filter folders by creator (username from `created_by.username`) |

> `uploaded_by` is only emitted when `created_by.username` is non-empty.

### Access Control (IndexingConfig)

| Field | Value |
|---|---|
| `access_check_object` | `project:{project_uid}` |
| `access_check_relation` | `viewer` |
| `history_check_object` | `project:{project_uid}` |
| `history_check_relation` | `auditor_guard` |

### Search Behavior

| Field | Value |
|---|---|
| `sort_name` | `name` |
| `fulltext` | _(none)_ |
| `public` | _(not set)_ |

### Parent References

| Ref | Condition |
|---|---|
| `project:{project_uid}` | Always set |

---

## Project Document

**Object type:** `project_document`

**NATS subject:** `lfx.index.project_document`

**Source struct:** `internal/domain/models/document.go` — `ProjectDocumentIndexData`, built by `ProjectDocument.IndexData()`

**Indexed on:** upload (create), update (name, description or folder), delete of a project document.

### Data Schema

| Field | Type | Description |
|---|---|---|
| `uid` | string | Document unique identifier |
| `project_uid` | string | UID of the owning project |
| `folder_uid` | string (optional) | UID of the folder this document belongs to |
| `name` | string | Display name of the document (unique per project) |
| `description` | string (optional) | Document description |
| `file_name` | string | Original file name from the upload |
| `file_size` | int64 | File size in bytes |
| `content_type` | string | MIME type of the file |
| `created_by` | object (optional) | User who uploaded the document. Object has `avatar` (string), `name` (string), `username` (string — LFX username). It never carries `email`: the record is readable at `viewer`, and only auditors may see a writer's email |
| `updated_by` | object (optional) | User who last updated the document. Same shape as `created_by`; identical to `created_by` on upload |
| `created_at` | timestamp | Creation time (RFC3339) |
| `updated_at` | timestamp | Last update time (RFC3339) |

### Tags

| Tag Format | Example | Purpose |
|---|---|---|
| `{uid}` | `doc-123` | Direct lookup by UID |
| `project_document_uid:{uid}` | `project_document_uid:doc-123` | Find documents by UID |
| `project_uid:{project_uid}` | `project_uid:proj-456` | Find all documents for a project |
| `folder_uid:{folder_uid}` | `folder_uid:folder-789` | Find all documents in a folder |
| `content_type:{content_type}` | `content_type:application/pdf` | Filter documents by MIME type |
| `uploaded_by:{username}` | `uploaded_by:alice` | Filter documents by uploader (username from `created_by.username`) |

> `folder_uid` tag is only emitted when `folder_uid` is set and non-empty. `content_type` and `uploaded_by` tags are only emitted when their respective fields are non-empty. Legacy KV records with only `uploaded_by_username` are normalized to `created_by.username` at index time after migration.

### Access Control (IndexingConfig)

| Field | Value |
|---|---|
| `access_check_object` | `project:{project_uid}` |
| `access_check_relation` | `viewer` |
| `history_check_object` | `project:{project_uid}` |
| `history_check_relation` | `auditor_guard` |

### Search Behavior

| Field | Value |
|---|---|
| `sort_name` | `name` |
| `fulltext` | _(none)_ |
| `public` | _(not set)_ |

### Parent References

| Ref | Condition |
|---|---|
| `project:{project_uid}` | Always set |
