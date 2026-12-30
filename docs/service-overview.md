<!-- Copyright The Linux Foundation and each contributor to LFX. -->
<!-- SPDX-License-Identifier: MIT -->

# Project Service Overview

This is the map of what the project service manages and how a write travels through it. It is the place to start when you need to understand the service before changing it. Exact payloads and subjects live in the contract docs it links to; this document does not repeat them.

| Looking for | Go to |
| --- | --- |
| HTTP endpoints, NATS subjects handled and published | [README.md](../README.md) |
| Building, running and testing locally | [DEVELOPMENT.md](../DEVELOPMENT.md) |
| Coding conventions, repo layout, review rules | [AGENTS.md](../AGENTS.md) |
| Messages sent to the indexer | [indexer-contract.md](indexer-contract.md) |
| Messages sent to fga-sync and the global team grants | [fga-contract.md](fga-contract.md) |
| What happens when a role holder has no LFID | [lfid-invite-flow.md](lfid-invite-flow.md) |
| Operational repair and inspection commands | [cmd/project-cli/README.md](../cmd/project-cli/README.md) |

## What the service owns

The service is the system of record for projects in the LFX platform and for the content attached to them. It stores everything in NATS JetStream (key-value buckets and one object store), publishes every change so the indexer and the access-control service stay in sync, and answers read-only questions from other services over NATS request/reply. There is no relational database.

## Resources

| Resource | What it is | Stored in |
| --- | --- | --- |
| Project base | Identity and descriptive fields: slug, name, stage, category, parent, legal entity, funding, URLs, contact email | `projects` KV |
| Project settings | The people and sensitive fields: roster of writers, auditors, meeting coordinators, mentorship program admins, plus executive director, program manager, opportunity owner, formation committee and mailing list UIDs, mission statement, announcement date | `project-settings` KV |
| Project formation | The license, contribution agreement and governance details the formation team maintains: software, specification, documentation and data licenses, contribution agreement requirement and URL, governance document URL, whether the project has repositories | `project-formation` KV |
| Link | A named URL attached to a project, optionally inside a folder | `project-links` KV |
| Folder | A named container, unique by name within a project, for links and documents | `project-folders` KV |
| Document | A file attached to a project, optionally inside a folder. Metadata and file are stored separately | `project-documents-metadata` KV and `project-documents` object store |

Base, settings and formation are separate records on purpose: access to settings is more restricted than access to the base (reading settings needs `auditor_guard`, writing needs `writer_guard`), and formation is writable only by `owner` (the formation and product support teams) and readable with `auditor_guard`. Each is indexed and authorized independently, with its own routes guarded at the gateway.

The formation record is created on its first write: a project with no record yet reads as an empty record with ETag `0`, and `PUT /projects/{uid}/formation` with `If-Match: 0` creates it (a second create is a `412`; a missing `If-Match` is a `428`). Unlike settings, every omitted field on that PUT is cleared. The record is removed, with its search document, when the project is deleted. The project is deleted first, so if that cleanup fails the call returns an error, a retry returns `404`, and the formation record and its search document are left behind; the failure is logged with the project UID so an operator can remove them.

Domain types are in `internal/domain/models/`. Types that other services receive over NATS are in `pkg/events/`.

## Project rules worth knowing

- **Update semantics.** `PUT /projects/{uid}` and `PUT /projects/{uid}/settings` are full replaces. On the base, `slug`, `description`, `name` and `parent_uid` must always be sent (omitting one is a `400`); every other writable field that is omitted is cleared, except `industry`, `technology` and `technical_activity_type` on the base, and `mentorship_program_admins`, `formation_lead`, `formation_committee_uid` and `formation_mailing_list_uid` on settings, which keep the stored value when omitted (send `[]`, `{}` or `""` to clear them). JSON `null` is treated exactly like an omitted field. For fields with an enum, UUID, URI, email or date format an empty string is a `400`, so omitting is the only way to clear them. Always send `stage`: omitting it clears the stored stage, skips every stage-gated rule below for that write, and for a project stored as `Prospect` or `Formation - Confidential` restores the global team grants and, if `public` is true, public read (see **Stage and access**). Omitting it does not skip the formation-team check: with FGA enabled, a caller outside the team who omits an existing stage gets a `403`. The per-field tables in the OpenAPI descriptions of the two operations are the source of truth for what each field requires, clears or preserves.
- **Slug.** Unique across projects, matching `^[a-z0-9][a-z0-9_\-]*[a-z0-9]$`. It can change: the new slug is reserved first, and the old slug's index key is removed after the update. If that removal fails the old key is left behind and logged; `project-cli inspect slug-index` finds such entries (see [KV layout](#kv-layout)).
- **Parent.** `parent_uid` is empty or the UID of an existing project. A project cannot be its own parent; longer cycles are not rejected on write and are reported by `project-cli inspect parents`. When FGA is enabled, changing the parent requires `writer_guard` on both the old and the new parent.
- **Stage changes.** When FGA is enabled, only members of the `formation` team can change a project's stage on `PUT /projects/{uid}`; anyone else gets a `403` that names the reason. Omitting `stage` on a project that has one clears it, so it counts as a change. Writes carrying the signed `v1_sync_helper` origin are exempt, so a stage set in PCC still lands. Every other field keeps the `writer_guard` rule.
- **Stage.** One of `Formation - Exploratory`, `Formation - Engaged`, `Active`, `Archived`, `Formation - On Hold`, `Formation - Disengaged`, `Formation - Confidential`, `Prospect`. A project submitted as `Archived` must carry an `entity_dissolution_date`.
- **Legal entity rules.** `PUT /projects/{uid}` and project creation validate the resulting record against the same rules as the legacy project service; a violation is a `400` that names the rule. `legal_entity_type` of `None` counts as undefined, and `0001-01-01` in `formation_date` or `entity_dissolution_date` clears the date.
  - `legal_entity_type` is required at `Formation - Engaged`, `Active` and `Archived`.
  - `legal_parent_uid` must reference an existing project when it is set or changed. Selecting LF Projects, LLC or JDF Projects LLC (found by the UIDs in `LF_PROJECTS_LEGAL_PARENT_UID` and `JDF_PROJECTS_LEGAL_PARENT_UID`, or by slug `lfprojects` and `jdf-llc` when unset) requires the type `Series LLC`, and a `Series LLC` must have one of those two legal parents at any stage.
  - At `Formation - Engaged`, `Active` and `Archived`, a `Subproject` or `Series LLC` needs both `legal_parent_uid` and `parent_uid`. `funding` of `Supported by Parent Project` needs `parent_uid` at every stage.
  - At `Active` and `Archived`, a type other than `Unofficial Subproject`, `Internal Allocation` or `Series LLC` needs `legal_entity_name` and `formation_date`.
  - With LF Projects, LLC as legal parent the name must end with `a Series of LF Projects, LLC`; with JDF Projects LLC it must start with `Joint Development Foundation Projects, LLC,` (both case-insensitive). The formats apply only when `legal_entity_name` is set; a Series LLC may omit it.
  - While the temporary `ARCHIVED_DISSOLUTION_DATE_REQUIRED_FROM` waiver is active, project creation skips the stage-gated required-field rules (entity type, parents, name, formation date) so legacy v1 projects can be imported; updates always enforce them.
  - `charter_url` and `entity_formation_document_url` must be `http` or `https` URLs.
- **Stage and access.** `Prospect` and `Formation - Confidential` projects withhold the writer, auditor and marketing-ops global team grants; the owner grant is always sent. They are also never publicly visible: whatever `public` says, no `user:*` viewer grant is sent and the search document is indexed as not public. The stored `public` value is kept and still returned by the API, so public read returns when the stage changes to any other. This applies to every writer, including writes carrying the `v1_sync_helper` origin. Both stages are matched by exact spelling (`StageWithholdsPublicAccess` in `internal/domain/models/project.go`). A project that was already public in one of these stages before this rule keeps its old grant and search document until they are republished; see [fga-contract.md](fga-contract.md#repairing-projects-already-public-in-a-withheld-stage).
- **Name.** Must not be blank, start with `{` or contain control characters. A `{`-prefixed name would make every NATS read of the project look like an error reply.
- **Deletion.** Only a project whose funding model is exactly `["Crowdfunding"]` can be deleted through the API. Child links, folders and documents are not removed; `project-cli inspect orphans` lists what is left behind.
- **Roles.** On a settings update, an entry whose email (trimmed, case-insensitive) matches an unambiguous stored identity in the same role that has a username takes the stored username, name and avatar without asking the auth service, ignoring the caller's values for those fields, so saving an unchanged verified roster makes no lookups. Every other entry with an email is resolved from the auth service by that email: a new or changed email, a person added to a different role, a stored entry without a username (a pending invitee or a scrubbed account), or stored duplicates of one email that disagree. Project creation resolves every entry. When the auth service does not know the email, the caller's username is cleared but the LFID already stored for that email in the role is kept. A failed username lookup fails the request before anything is written; a failed name or avatar lookup does not. On the lookup path, non-empty auth-service profile values replace the caller's name and avatar; missing, empty or failed metadata leaves the caller's display values in place. An entry without an email keeps whatever username it carries; that is how machine-to-machine principals are retained, and it is not checked against the auth service. A role holder with no username gets an invite request instead of an email; see [lfid-invite-flow.md](lfid-invite-flow.md).
- **Stored identities are not refreshed on save.** A reused identity stays as stored until the entry changes, the user's account is deleted (`HandleUserDeleted` blanks the username, which forces a lookup on the next save) or invite acceptance fills it in. A settings update reads the stored record and its revision together; a stale `If-Match` is rejected with a conflict before any lookup, and the revision check on the write rejects a record that changed in between. Who may edit settings is unchanged: `writer_guard` on the project.

## KV layout

Records are JSON, keyed by UID. Several buckets also hold index keys next to the records. These are written and read only by the repository layer in `internal/infrastructure/nats/` and are named in `pkg/constants/nats.go`.

| Bucket | Key | Value | Purpose |
| --- | --- | --- | --- |
| `projects` | `<projectUID>` | project base JSON | The record |
| `projects` | `slug/<slug>` | project UID | Slug to UID lookup. Reserved with a conditional create, so two concurrent creates for one slug have exactly one winner |
| `project-settings` | `<projectUID>` | settings JSON | The record |
| `project-formation` | `<projectUID>` | formation JSON | The record. Absent until the first formation write |
| `project-links` | `<linkUID>` | link JSON | The record |
| `project-links` | `lookup/project-links/<projectUID>/<linkUID>` | link UID | Per-project index, so a project's links can be listed |
| `project-folders` | `<folderUID>` | folder JSON | The record |
| `project-folders` | `lookup/project-folders/<sha256(projectUID\|name)>` | folder UID | Reserves the folder name within the project |
| `project-documents-metadata` | `<documentUID>` | document metadata JSON | The record |
| `project-documents-metadata` | `lookup/project-documents/<sha256(projectUID\|name)>` | document UID | Reserves the document name within the project |
| `project-documents` object store | `<documentUID>` | file bytes | The file |

The service starts without the `project-formation` bucket. Until it exists, the formation endpoints return 503 and project deletion has no formation record to remove.

Three rules follow from this layout:

- A link, folder or document UID from a caller must have the shape of a UID before it is used as a key (`domain.IsValidUID`, applied in `kvCollection.getForProject`), so index and reservation keys cannot be read by guessing. Project UIDs are validated as UUIDs at the HTTP and NATS boundaries.
- A sub-resource must belong to the project in the route. Heimdall authorizes only the project in the path (`/projects/:uid/...`), so the service itself confirms the record's `project_uid` matches and reports it as not found otherwise (`kvCollection.getForProject`). A new sub-resource read or write must go through it or repeat the check, otherwise a writer on one project could reach another project's content.
- The record, not the index key, is the source of truth, with one exception in how lists are built: a project's links are listed by following its `lookup/project-links/<projectUID>/` keys, so a link whose index key is missing is absent from that list even though its record exists (a stale key whose record is gone is skipped with a warning). Other listings scan the records and skip index keys (`slug/` in the `projects` bucket, `lookup/` elsewhere). `project-cli inspect children` reports records without their index key and index keys without their record.

### Revisions

The JetStream revision of a record is its ETag. `GET` returns it as the `ETag` header; `PUT` and `DELETE` send it back as `If-Match`. Updates and deletes are compare-and-swap on that revision, and a stale revision becomes `ErrRevisionMismatch` (HTTP 409). Setting `SKIP_ETAG_VALIDATION=true` makes the service read the current revision itself; it exists for local development only.

## How a write travels

Every write follows the same shape: validate, write the KV record, then publish.

1. **Validate** the payload and, where it names other resources, check they exist (parent project, folder) and that the caller may use them.
2. **Write the record** with a conditional or revision-checked KV operation. Name and slug reservations are taken first and released again when the record write is confirmed not to have committed (for a new project, only after re-reading the base).
3. **Publish** to the consumers that must follow the change:
   - the indexer, for search (`lfx.index.*`);
   - fga-sync, for access control (`lfx.fga-sync.update_access` or `delete_access`), a full sync of the project's relations. Only project writes publish to fga-sync: links, folders and documents have no relations of their own and are authorized through their project;
   - for settings changes, the `project_settings.updated` event, which this service itself consumes to send role-change emails and invites;
   - for a new link or document, a created event that this service consumes to email the project's writers and auditors.

Projects and content publish differently:

- **Project writes** (create, update, delete, settings) publish concurrently and wait. If any publish fails, the request returns an internal error.
- **Link, folder and document writes** publish from background goroutines with a detached context (`publishIndexer` and the created-event goroutines). A failed publish is logged as a warning and the request still succeeds.

| Operation | Record written | Published |
| --- | --- | --- |
| Create project | base, settings, slug index | indexer (base and settings), FGA, settings-updated event |
| Update base | base, slug index if the slug changed | indexer; FGA when `public`, `parent_uid` or the stage's grant gating changed, and on every update of a `Prospect` or `Formation - Confidential` project |
| Update settings | settings | indexer, FGA, settings-updated event with the before and after snapshot |
| Delete project | base, slug index, settings | indexer deletes, FGA `delete_access` |
| Create link, folder or document | record, index or name reservation, and for a document the file | indexer (background); for a link or document also a created event (background) |
| Update link | record, written at the `If-Match` revision (compare-and-swap) | indexer update (background); no created event and no FGA message |
| Delete link, folder or document | record, then its index or name-reservation key; for a document, its file (background, a failure is only logged) | indexer delete (background) |

Update base deliberately does not republish role access unless a field that affects it changed. When none of them changed, a withheld project's access is still re-sent, without roles, so that send cannot re-grant a user. When one did change, the full message is built from settings, roles included. The settings update is the authoritative publisher of role changes, and republishing access from a base update could re-grant a user that a concurrent settings write had just revoked.

### Authenticated settings-event origin

The public `events.ProjectSettingsUpdatedMessage` contract in `pkg/events/project.go`
on `lfx.projects-api.project_settings.updated` includes an optional `origin` string.
Both HTTP project creation and settings updates copy it from the optional signed
Heimdall JWT claim `lfx_origin` (`events.OriginClaim`). The only supported non-empty
claim is `v1_sync_helper` (`events.OriginV1SyncHelper`). Signature, PS256 algorithm,
issuer, audience, expiry and principal validation still apply. Unknown non-empty
strings or non-string claims reject authentication; absent, empty or null claims
mean unspecified/legacy origin. Local mock authentication never trusts token origin.
Plain HTTP headers and JSON payload fields cannot set the authenticated origin.

Origin identifies the integration, **not** the person. The JWT principal remains
the impersonated human; `Actor.Username`, audit stamps and notification attribution
are unchanged. Origin is per request/event, not a stored property of a project, so
a later direct edit by the same human has no inherited sync origin.

Consumers must trust only the service's event subject and its existing NATS access
boundary: the event itself is not separately signed. Protect publish permissions
and Heimdall signing keys; possession of a trusted signing key already permits
impersonation. Origin is not a new authorization grant or a way to disable notifications.

Old consumers ignore the additive field. New consumers treat a missing/empty origin
as legacy, not proof of a direct v2 edit; unknown event values must not be classified
as v1. The sync-helper drops exactly `v1_sync_helper` before pending-write comparisons,
preventing relayed PCC edits from echoing back even when the actor is a human.

Rollout requires a released SDK containing the canonical field/constants and an
origin-aware project-service on **all** replicas before relying on bridge suppression.
Then deploy the origin-signing/consuming bridge. Old service replicas discard the
claim and old bridge processes do not sign it; either combination still emits
unclassifiable legacy events. Maintain the staff-edit freeze and single enabled
writer through pod transitions and wait for in-flight work/replication to settle
before resuming edits. No replay or drift repair is implied. This prevents signed
origin echoes, not all concurrent writes: the v1 staff PATCH still has no CAS.

### Documents and folders

- Upload needs a name, a file name and a non-empty file of up to 10 MB, with an allow-listed content type. The bytes are sniffed: an allow-listed sniffed type replaces the declared one, a sniffed type outside the list is rejected, and when sniffing cannot tell (`application/octet-stream`, as for legacy `.doc` or `.xls`) the declared type is kept unverified. The name reservation is taken first, then the file is stored, then the metadata. A failure after a step undoes the earlier steps.
- A folder name is unique within its project. A folder that still contains a link or document cannot be deleted.
- **Renaming a folder** (`PUT /projects/{uid}/folders/{folder_uid}`) changes only its `name`, which is limited to 255 characters. Links and documents refer to a folder by UID, so none of them changes. The name reservation moves exactly as it does for a document rename, with the same token, revision guards and read-back (see the next item): a name another folder holds is a conflict that changes nothing, and the folder and document renames share one implementation (`namedCollection` in `internal/infrastructure/nats`).
- **Updating a document** replaces its `name`, `description` and `folder_uid`; the file is not touched, and omitting `folder_uid` moves the document to the project root. A rename moves the name reservation: the new name is reserved first (a name another document holds is a conflict that changes nothing), the record is written at the caller's `If-Match` revision (a request that ended after the name was reserved never sends the write, so the new name is released at once), and the old name is released once the write has landed. The reservation's value is the document UID and a token only that call knows (`<uid>#<token>`; the delete accepts the bare UID too). After a write error that is not a refusal the record is read back on a context detached from the request, and the keys follow what it holds: a record that is exactly the bytes written is a success (and is indexed), a record that can no longer take the write releases the new name, a deleted record releases both names, and a record still holding the old name at the revision the write was sent at keeps the new name reserved and logs an error, because the write may still land. A read-back older than the revision the write was sent at is a stale read from a lagging replica, so it is treated like an unreadable record and both names are kept. The settlement assumes that a record read earlier in the same call does not later read as missing from a replica that never saw it; the KV API has no authoritative read to confirm that. In the cases where both keys are kept (the record still holds the old name at the revision the write was sent at, or it cannot be read, decoded or trusted), the new name stays locked until the key is removed, and a retry of the same rename conflicts until then. Every release is guarded by the revision the key had, so a key another writer took over is left alone.
- **Known gap: folder delete race.** Creating a link in a folder, or moving a link or document into one, checks that the folder exists and then writes the link; deleting a folder checks that it is empty and then deletes it. The two writes use different keys and nothing ties them together, so a delete that lands between the check and the write can leave a link pointing at a folder that no longer exists, and it skips the not-empty rule. Nothing repairs this yet (see the index-drift note under [When publishing fails](#when-publishing-fails)).
- A link's `name` is limited to 255 characters, its `url` to 2048 and its `description` to 4096; the API rejects longer values on create and update.
- A document's `name` is limited to 255 characters and its `description` to 4096 on update; upload does not cap them, so a document uploaded with a longer name has to be shortened to be renamed.

### Settings written by events

Project settings are also written by three inbound event handlers, not only by `PUT /projects/{uid}/settings`: `HandleInviteAccepted` promotes email-only role holders to their LFID once they accept an invite, `HandleUserEmailVerified` does the same when the auth service reports that their email is verified on a new account (so signing up without the invite link still grants the role), and `HandleUserDeleted` scrubs a deleted user's username (`lfx.v1-sync-helper.user.deleted`). All three update the settings with a revision check, then republish the indexer and FGA messages through `republishProjectSettings`. No request is waiting on them, so a failure there is logged rather than returned.

### When publishing fails

The KV record is written before anything is published and there is no outbox, so a failed publish leaves the data saved and the index or access state behind. For project writes the caller also sees an error; for link, folder and document writes the failure is only a warning in the logs, so the drift is silent. Reusing stored role identities removes most auth-service calls from a settings save, but not this failure: a settings request that returns an error after the write may still have saved the new roles.

Creating a project has one more partial state. The base record and slug are written first, then the settings. If the settings write fails, the base and the slug are deliberately kept, the request returns an error and nothing is published: the project exists in KV without settings, a search document or FGA tuples, and retrying with the same slug is rejected because the slug is taken. `project-cli inspect project` shows what exists in each store for one project.

The repair and inspection tools are in `project-cli`:

- `inspect index-drift` lists records missing from search. Only projects can be republished, with `sync reindex-projects` (and `--include-access` to republish access too); a missing link, folder or document has no repair command yet.
- `inspect settings-access` and `sync verify-global-grants` compare FGA tuples with what the records call for.
- `inspect children` checks index keys against records, and `inspect orphans` lists content whose project is gone.
- `inspect slug-index` checks global uniqueness from project records as well as index consistency, listing every UUID in each duplicate group. Existing duplicates require a dependency and mapping audit before [approved reconciliation](../scripts/admin-delete-project/README.md#reconciling-duplicate-projects); reserving new slugs does not repair historical duplicates.

## Reads over NATS

Other services read project data through request/reply handlers rather than the HTTP API: names, slugs, logos, writers, settings, parent UID, slug-to-UID and project listing. The handlers are in `internal/service/project_handlers.go`, and the subjects are listed in [README.md](../README.md). A failed read is returned as a JSON error envelope, which is why project names are validated against a leading `{`.

## Authorization

Two layers, both outside the request handlers' business logic:

- **Heimdall** authenticates the JWT and enforces the per-route rules in `charts/lfx-v2-project-service/templates/ruleset.yaml`. Adding or changing an endpoint means updating that ruleset.
- **OpenFGA** holds the relations those rules check (`viewer`, `writer_guard`, `auditor_guard`, `owner`, and `writer` on the parent for `POST /projects`, which must stay `writer` rather than `writer_guard`; see [AGENTS.md](../AGENTS.md#authorization-openfga)). This service never evaluates FGA itself except for one inline check: changing a project's parent asks fga-sync whether the caller may write both parents (`FGA_ENABLED`).

The per-endpoint requirements are listed in [AGENTS.md](../AGENTS.md#authorization-openfga).
