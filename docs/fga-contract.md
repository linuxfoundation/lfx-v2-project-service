# FGA Contract — Project Service

This document is the authoritative reference for all messages the project service sends to the fga-sync service, which writes and deletes [OpenFGA](https://openfga.dev/) relationship tuples to enforce access control.

The full OpenFGA type definitions (relations, schema) for all object types are defined in the [platform model](https://github.com/linuxfoundation/lfx-v2-helm/blob/main/charts/lfx-platform/templates/openfga/model.yaml).

**Update this document in the same PR as any change to FGA message construction.**

---

## Object Types

- [Project](#project)

---

## Message Format

All messages use the generic FGA message format on the following NATS subjects:

| Subject | Used for |
|---|---|
| `lfx.fga-sync.update_access` | Create and update operations |
| `lfx.fga-sync.delete_access` | Delete operations |

Each message carries `object_type`, `operation`, and a `data` map. The sections below describe the `data` contents for each object type.

### Delivery Semantics

Project create and settings update always publish `lfx.fga-sync.update_access` asynchronously. Base update publishes it only when `Public` or `ParentUID` changed from the stored value, or when the stage moved into or out of `Prospect` or `Formation - Confidential` (which withholds or restores the gated global team grants and the public grant); otherwise no FGA message is sent, except that a base update which leaves a project in `Prospect` or `Formation - Confidential`, and changes neither `Public`, `ParentUID` nor the withheld status, re-sends its access with no user relations and lists them in `exclude_relations`, which removes a leftover public or gated grant without touching direct users. `X-Sync` is accepted for backward compatibility but has no effect: `CreateProject`, both update methods, and `DeleteProject` always call `SendIndexerMessage` inside an `errgroup` and `g.Wait()`, which waits for the NATS publish call, not for indexing. `X-Sync` does not wait for FGA processing or OpenFGA convergence.

Project deletion also publishes `lfx.fga-sync.delete_access` asynchronously. `X-Sync` has no effect on project indexer deletion behavior and does not wait for FGA deletion processing or OpenFGA convergence. Link, folder, and document writes always publish their indexer messages in a background goroutine, so publish errors are logged and not returned to the caller, whatever `X-Sync` says.

---

## Project

**Source structs:** `internal/domain/models/project.go` — `ProjectBase` and `ProjectSettings`

**Synced on:** create, update of project base (only when `Public` or `ParentUID` changed, the stage crossed the withheld-stage boundary, or the project is in a withheld stage), update of project settings, delete of a project.

### Access Config

| Field | Value |
|---|---|
| `object_type` | `project` |
| `public` | `ProjectBase.Public`, but always `false` when the stage is exactly `Prospect` or `Formation - Confidential` |

### Relations

| Relation | Value | Condition |
|---|---|---|
| `writer` | Usernames from `ProjectSettings.Writers` | Only when at least one writer has a non-empty username |
| `auditor` | Usernames from `ProjectSettings.Auditors` | Only when at least one auditor has a non-empty username |
| `meeting_coordinator` | Usernames from `ProjectSettings.MeetingCoordinators` | Only when at least one meeting coordinator has a non-empty username |
| `executive_director` | Username from `ProjectSettings.ExecutiveDirector` | Only when `ExecutiveDirector.Username` is non-empty |
| `mentorship_program_admin` | Usernames from `ProjectSettings.MentorshipProgramAdmins` | Only when at least one mentorship program admin has a non-empty username |

> Usernames are the `Username` field of each `UserInfo` entry (LFX usernames). Before persisting a create, `enrichAllRoleFields` overwrites `Username` on every entry that includes an email address with the value returned by `lfx.auth-service.email_to_username`. On a settings update, `enrichUpdatedRoleFields` first reuses an unambiguous stored identity with a non-empty username matched by normalized email in the same role, replacing the caller's username, name and avatar without an auth lookup. All other supplied entries go through `enrichAllRoleFields`; see the [role identity rules](service-overview.md#project-rules-worth-knowing) for the reuse and lookup conditions. Unknown emails (`ErrUserNotFound`) clear the request username so a caller-supplied value cannot become an FGA principal. `convertUsersFromAPI` / `convertUserFromAPI` then **preserve any already-stored LFID** matched by email (slice roles and singleton roles such as `executive_director`), so a lookup miss cannot omit the relation key and cause fga-sync to delete existing tuples. Account deletion still scrubs usernames via `HandleUserDeleted`. Entries with a username but no email are left untouched. Empty usernames are omitted from the published relation lists (pending invites are not FGA principals). When a role slice is empty, the relation key is omitted so fga-sync deletes that relation — that is intentional empty-list semantics, not a lookup failure.

### Backfill variant: `exclude_relations`

`project-cli sync reindex-projects --include-access --keep-direct-users` and a base update of a withheld project that leaves `Public`, `ParentUID` and the withheld status unchanged set `exclude_relations` on the project `update_access` message, listing the five relations in the table above: `writer`, `auditor`, `meeting_coordinator`, `executive_director` and `mentorship_program_admin`. fga-sync then skips deleting existing tuples on those relations, so a direct user tuple that project settings do not list survives. It still writes every tuple the message carries, and the `global_*` references are not excluded, so stage-gated grants stay removable. This applies to the ROOT access message as well.

Apart from a base update of a withheld project that leaves `Public`, `ParentUID` and the withheld status unchanged (see [Delivery Semantics](#delivery-semantics)), every service-path message (create, update, settings update) leaves `exclude_relations` unset and stays full-state: a user removed from settings loses the tuple, and an omitted relation key deletes that relation. Do not rely on the backfill variant for role removal.

### Project role ownership

Project service is the authoritative owner of project-scoped role storage, assignment, and FGA emission. That includes all project-level roles emitted to `project` tuples, including the project-wide mentorship admin role (`project#mentorship_program_admin`).

The intended model is single-authority ownership: project service owns the source-of-truth roster and publishes it as the `mentorship_program_admin` relation in the full-state `update_access` message. Project deletion removes all project tuples through `delete_access`. Mentorship should consume the inherited project relation for cross-program admin checks, not maintain a separate project-role roster and rely on a bridge such as `exclude_relations` to avoid deleting the other service's tuples.

This keeps project-role lifecycle management in one place and avoids the failure mode where two services race on full-state access sync and each service silently strips the other's direct tuple.

### Deployment prerequisite

The deployed OpenFGA model must define `project#mentorship_program_admin` before
this service publishes the relation. There is no existing project-level
mentorship-admin roster to backfill; the relation starts empty and is populated
from project settings as administrators are assigned. Any full-state
`update_access` for a project with an empty roster omits the relation and
therefore removes its existing mentorship-admin tuples.

On `PUT /settings`, omitting `mentorship_program_admins` preserves the stored
roster. Send an explicit empty list to clear it.

### References

| Reference | Value | Condition |
|---|---|---|
| `parent` | `"project:{ParentUID}"` | Only when `ProjectBase.ParentUID` is non-empty |
| `global_owner` | `"team:formation#member"`, `"team:product-support#member"` | Always, whatever the stage |
| `global_writer` | `"team:global-project-writers#member"` | Unless `ProjectBase.Stage` is exactly `Prospect` or `Formation - Confidential` |
| `global_auditor` | `"team:lf-staff#member"`, `"team:global-project-auditors#member"` | Same condition as `global_writer` |
| `global_marketing_ops` | `"team:marketing-ops#member"` | Same condition as `global_writer` |

The four `global_*` relations are typed `[team#member]` in the model, so they are sent as references (full subjects), not as username relations. Omitting a withheld relation is what withdraws it: fga-sync deletes `team:` tuples on `global_*` relations that an `update_access` message no longer carries, so a project moving into `Prospect` or `Formation - Confidential` loses those grants and regains them when it moves out. `global_owner` is never withheld, because `owner` composes into `writer` and a direct `writer` grant cascades to child projects, so withholding it would not withhold anything. The deployed OpenFGA model must define all four relations on `project`.

The public grant follows the same stages. fga-sync writes `user:*` as `viewer` when `public` is `true` and deletes that tuple when it is not, so sending `false` is what withdraws public read. The stored flag is not changed: when the stage moves to any other, the next message sends it again. The same applies to the `public` field of the search document (see [indexer-contract.md](indexer-contract.md)).

Withdrawing a tuple is not the same as withdrawing every access it feeds. No access that `global_writer` or `global_auditor` grants is inherited by a child project, so withholding them on a project removes that access there. `global_marketing_ops` feeds two relations that behave differently. `campaign_manager` does not inherit from the parent, so withholding the tuple removes campaign management on the project once the legacy `marketing_ops` relation, which still cascades from the root, has been removed. `marketing_auditor` does inherit from the parent, so a withheld project still receives marketing read from any ancestor that holds the grant. That read gap is accepted (lfx-self-serve#2577): `marketing_auditor` confers no way to discover a project. The verifier checks the tuples, not the resulting access.

### Repairing projects already public in a withheld stage

A project stored as `public` in `Prospect` or `Formation - Confidential` before this rule existed keeps its `user:*` tuple and public search document until both are sent again. There is no automatic migration. A base update of the project repairs both, and a settings update republishes access but not the project document. Nothing repairs a project that nobody writes to, so after release list the projects in the two stages and repair each one:

```sh
nats req lfx.projects-api.list_projects '{"stages":["Prospect","Formation - Confidential"]}'
go run ./cmd/project-cli sync reindex-projects --project-uid=<uid> --force --include-access --keep-direct-users --update
```

### Delete

On delete, only `uid` is sent — all FGA tuples for `project:{uid}` are removed by the fga-sync service.

---

## Triggers

| Operation | Object Type | Subject | Notes |
|---|---|---|---|
| Create project | `project` | `lfx.fga-sync.update_access` | Always sent |
| Update project base | `project` | `lfx.fga-sync.update_access` | When `Public` or `ParentUID` changed from stored value or the stage moved into or out of `Prospect` or `Formation - Confidential`; otherwise on every update of a project in those stages, without user relations |
| Update project settings | `project` | `lfx.fga-sync.update_access` | Always sent |
| Invite acceptance (`HandleInviteAccepted`) | `project` | `lfx.fga-sync.update_access` | After KV promotion of email-only entries to LFID; indexer is also refreshed. `project_settings.updated` is not emitted. |
| Username scrub (`HandleUserDeleted`) | `project` | `lfx.fga-sync.update_access` | After KV username clear; indexer is also refreshed. `project_settings.updated` is not emitted. |
| Delete project | `project` | `lfx.fga-sync.delete_access` | Always sent |
| Admin force-delete (`scripts/admin-delete-project`) | `project` | `lfx.fga-sync.delete_access` | Sent after indexer deletes, before slug/settings KV cleanup; fires regardless of `--cascade-children` |
| `project-cli sync reindex-projects --include-access` | `project` | `lfx.fga-sync.update_access` | Manual repair path, opt-in only — see `cmd/project-cli/README.md` |
| `project-cli sync reindex-projects --include-access --keep-direct-users` | `project` | `lfx.fga-sync.update_access` | Backfill path: same message plus `exclude_relations`, see below |

---

## Access Check RPC

The project service sends an **outbound request/reply** to fga-sync to verify caller authorization when a project's parent changes. This is distinct from the fire-and-forget update/delete messages above.

**Subject:** `lfx.access_check.request`

**Request payload:** a single UTF-8 string in the form:

```
object#relation@user
```

For parent-change checks the fields are:

| Field | Example | Description |
|---|---|---|
| `object` | `project:00000000-0000-0000-0000-000000000001` | The parent project being checked (`project:<uid>`) |
| `relation` | `writer_guard` | The relation the caller must hold: a direct writer or a member of the global writer team |
| `user` | `user:alice` | The principal from the request JWT (`user:<username>`) |

**Response payload:** newline-delimited lines, each in the form:

```
object#relation@user\tallowed
```

where `allowed` is the literal string `true` or `false`. The checker reads the line whose leading tuple matches the request and returns `true` when `allowed` is `true`. Unrecognised or malformed lines are ignored.

The reply travels over an unauthenticated core-NATS inbox, so the checker collects every reply that arrives within a short window (100 ms) of the first and fails with an error, never an allow, when they disagree or too many arrive. Detection is best effort: a spoofed reply that lands before a slow genuine one, or alone, is not caught. A single legitimate responder costs the checker that window on every call.

**When it fires:** `UpdateProjectBase` — only when `parent_uid` in the request differs from the stored value. One request is sent for the old parent (detach) and one for the new parent (attach), each in sequence. When `parent_uid` changes to empty (detach to root), only the old-parent check runs.

**Denial semantics:** a `false` response, or a response that contains no matching tuple, is treated as denied and the endpoint returns HTTP 403 `ForbiddenError`. A NATS error (timeout, no responders, conflicting or flooded replies) returns HTTP 500. The check is skipped entirely when `FGAChecker` is nil (i.e., when `FGA_ENABLED=false`).
