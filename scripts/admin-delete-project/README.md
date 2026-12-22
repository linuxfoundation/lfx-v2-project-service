# admin-delete-project

Out-of-band admin utility for **removing projects that the regular
`DELETE /projects/:id` API refuses to delete** (e.g. projects whose
`funding_model != ["Crowdfunding"]` but which need to be cleaned up because
they are orphaned / no longer visible in the UI / created in error).

> This script bypasses the API-layer guards. It mirrors the cleanup the
> service would do internally (`internal/service/project_operations.go::DeleteProject` +
> `internal/infrastructure/nats/repository_project.go::DeleteProject`) by reusing the
> production `MessageBuilder` and the same NATS subjects / KV keys. Use with care.

## What it does, per UID

1. **Audit** (read-only): reads `projects/<uid>`, `projects/slug/<slug>`, and
   `project-settings/<uid>`. Captures all values + revisions to a JSON file.
2. **Child report (non-blocking)**: scans `project-links`, `project-folders`,
   and `project-documents-metadata` for any record that references this project
   and reports them (logged + captured in the audit file). Children do **not**
   block the delete; they are left in place unless `--cascade-children` is passed.
3. **Deletes `projects/<uid>`** with `LastRevision` CAS — this is the authoritative
   ownership check. If the revision has changed since the audit (concurrent update),
   the run aborts here before any external side-effects.
4. **Publishes indexer deletes** to NATS (fire-and-forget),
   *after* the CAS succeeds:
   - `lfx.index.project` with `{"action":"deleted","data":"<uid>"}`
   - `lfx.index.project_settings` with the same shape

   Publishing after the KV delete avoids the inconsistency window where the
   project is absent from OpenSearch but still live in NATS. If the indexer
   publish fails, the base record is already deleted — re-run the script to
   retry the indexer publish (the KV entry is gone so the CAS step will be
   skipped cleanly).
5. **Publishes `lfx.fga-sync.delete_access`** for `project:<uid>`, mirroring
   the production `DeleteProject` path. This triggers revocation of all OpenFGA
   authorization tuples for the project; delivery is asynchronous (fire-and-forget
   via `conn.Publish`) and OpenFGA convergence is not waited for. Once fga-sync
   has processed the message, any remaining child resources (links, folders,
   documents) become unreachable to former members, even when `--cascade-children`
   is not passed.
6. **Deletes remaining KV entries**:
   - `projects/slug/<slug>` only when the audited value equals the deleted UID, using `LastRevision` CAS on the audited revision. An index owned by a different project is preserved; a changed revision reports a cleanup failure rather than deleting the new owner's entry. Settings cleanup is still attempted, and any FGA, slug and settings failures are returned together.
   - `project-settings/<uid>`
   - `project-formation/<uid>`, when the bucket exists. It is read again after the project is deleted, saved to the audit file, and deleted at that revision

   Its indexer delete (`lfx.index.project_formation`, same shape as above) is published after
   this cleanup, whenever the `project-formation` bucket exists, so a rerun republishes it if an
   earlier publish failed.

> **Rerunning:** the script rewrites the audit file, and a later run can no longer read what an
> earlier one deleted. Always give a rerun a new `--audit-file` path (the default is timestamped)
> so the earlier snapshot is kept for rollback.

### What it does **not** do

- **KV-CAS-first ordering.** The base KV record is deleted with CAS before any
  indexer publish. If the indexer is unhealthy, the base record will already
  be gone — re-run the script to retry the indexer publish (the missing KV
  entry is skipped cleanly). Indexer publishes are always fire-and-forget;
  the `--sync` flag is accepted but has no effect (see Delivery note below).

## Safety properties

- **Dry-run by default.** `--dry-run=true` is the default; you must explicitly
  pass `--dry-run=false` to perform any writes.
- **Audit-before-write.** The JSON audit file is written to disk *before* any
  mutating call. Keep it as your rollback record.

  > ⚠️ **Sensitive data:** the audit file captures the full `project-settings` KV
  > value, which includes member emails and other PII. Delete the file after you
  > no longer need it as a rollback reference (e.g. once you've confirmed the
  > deletion was successful).
- **Idempotent.** Re-running after partial completion is safe — entries that
  are already gone are logged and skipped.
- **CAS on base delete.** Won't clobber a concurrent update to `projects/<uid>`.
- **Ownership and CAS on slug cleanup.** Removing a stale duplicate does not remove the canonical project's slug index. An already-absent slug is treated as cleaned up.
- **Fire-and-forget indexer publish.** Indexer messages are always published
  fire-and-forget via `conn.Publish` since `lfx-v2-indexer-service#68` migrated
  the indexer to a JetStream durable consumer. The `--sync` flag is accepted
  for backwards compatibility but has no effect. `conn.Publish` returns after
  local buffering only — it does **not** confirm that the JetStream stream has
  accepted the message. If confirmed indexer propagation is critical after a
  destructive run, query OpenSearch directly to verify the project is absent.
  The JetStream stream provides at-least-once delivery for messages it does
  accept (durable consumer, exponential-backoff NAK on handler failure).
- **Children are non-blocking.** Any `project_link`, `project_folder`, or
  `project_document` referencing the UID is reported but left in place (unless
  `--cascade-children` is passed); the delete still proceeds. The
  `lfx.fga-sync.delete_access` publish triggers revocation; once fga-sync
  processes the message, those children are no longer reachable by former members.

## Reconciling duplicate projects

This utility is a deletion tool, not an automatic merge. It does not repair v1 mappings, move dependent resources, or prevent reverse-sync events from recreating resources. Keep incident identifiers and audit output in the private operational ticket, not in source or public PRs.

1. Run `project-cli inspect slug-index` to identify every duplicate group from stored records, including all UUIDs and the current index target. Quiesce writes and rerun before remediation; a live scan is not an atomic snapshot.
2. For **each** UUID, audit the base, settings, search documents, access tuples, child projects (including legal-parent references), links, folders, documents, and references held by other services such as committees, meetings, votes, surveys and mailing lists. The script's child scan covers only links, folders and documents and does not block deletion. Neither it nor `inspect project` is a complete cross-service dependency audit.
3. Read both directions of the v1 mapping for every UUID. Select a canonical project using the mappings, current data and dependencies; the current index target and timestamps alone are not sufficient. Preserve or rehome data and permissions before deleting any copy.
4. Obtain explicit approval for the exact operational plan, including how v1-sync-helper will be coordinated to avoid unintended reverse-sync effects and how stale mappings will be reconciled. Mapping writes belong to the sync-helper operational procedure, not this utility.
5. Build the corrected utility and run it in its default dry-run mode for only the approved stale UUID. Do not use `--skip-child-scan` unless an independent audit already covered those children, and do not use `--cascade-children` to dispose of data that needs preservation. Keep the audit/backup file access-controlled.
6. After approval, execute the reviewed deletion and mapping reconciliation. The slug index is preserved if it belongs to the canonical UUID. If any operation fails, stop and reconcile the partial state using the backup: a later fresh audit cannot rediscover the original slug once the base has been deleted, so a plain rerun is not a complete cleanup recovery.
7. Verify the canonical project remains readable and indexed, retains its approved permissions and dependencies, and has consistent mappings in both directions. Verify stale project/settings search documents and access tuples are removed, and stale mappings cannot resolve to the deleted UUID. Rerun `inspect slug-index` and review any remaining groups individually.

No production mutation is implied by adding this tooling. Detection, approved reconciliation and post-operation verification are separate steps.

## Usage

### 1. Port-forward NATS from the prod cluster

```bash
# Replace `lfx` / svc name to match your cluster.
kubectl -n lfx port-forward svc/lfx-platform-nats 4222:4222
```

Optionally, port-forward OpenSearch too — useful for the post-run verification step:

```bash
kubectl -n lfx port-forward svc/opensearch-cluster-master 9200:9200
```

### 2. Build the script

Build into `bin/scripts/` (the whole `bin/` tree is gitignored, so the
compiled binary never gets committed):

```bash
go build -o bin/scripts/admin-delete-project ./scripts/admin-delete-project
```

### 3. Dry-run first (default)

Set `NATS_USER` / `NATS_PASS` to match the credentials in your active NATS
context (`nats context info`). The URL and port must match the local port-forward
endpoint (check with `nats context ls`).

```bash
NATS_USER=local \
NATS_PASS='<password-from-nats-context>' \
./bin/scripts/admin-delete-project \
  --nats-url nats://0.0.0.0:62812 \
  --uid a6efa0cd-b8e2-4389-acb7-c4e77518ad39 \
  --uid 108c0a98-79d2-4406-902d-e6682b34cf97 \
  --skip-child-scan
```

> **Why `--skip-child-scan`?** These two projects have been verified to have no
> child links/folders/documents. Skipping the scan avoids opening four extra
> KV/ObjectStore handles over the port-forward, which would otherwise cause a
> prolonged wait.

This produces:

- Structured log lines describing every key/value it found.
- `./admin-delete-audit-<timestamp>.json` containing the full backup
  (base record, slug-mapping, settings, formation) for every UID.

Review the audit file. Confirm the slugs and names match the projects you
intend to delete.

### 4. Execute

```bash
NATS_USER=local \
NATS_PASS='<password-from-nats-context>' \
./bin/scripts/admin-delete-project \
  --nats-url nats://0.0.0.0:62812 \
  --uid a6efa0cd-b8e2-4389-acb7-c4e77518ad39 \
  --uid 108c0a98-79d2-4406-902d-e6682b34cf97 \
  --skip-child-scan \
  --dry-run=false
```

Watch the logs. Expected per UID:

```text
deleted projects/<uid>      revision=<n>
published indexer delete    subject=lfx.index.project
published indexer delete    subject=lfx.index.project_settings
published fga delete_access subject=lfx.fga-sync.delete_access
deleted slug reverse-lookup slug_key=slug/<slug>
deleted project-settings/<uid>
project deleted             uid=<...> slug=<...>
```

### 5. Verify

NATS KV — the records should be gone:

```bash
nats kv get projects a6efa0cd-b8e2-4389-acb7-c4e77518ad39        # expect: key not found
nats kv get projects slug/os-tsc                                  # expect: key not found
nats kv get project-settings a6efa0cd-b8e2-4389-acb7-c4e77518ad39 # expect: key not found
```

OpenSearch — check that no docs remain for the deleted UID:

```bash
curl -s 'http://localhost:9200/resources/_count' \
  -H 'content-type: application/json' \
  -d '{"query":{"term":{"object_id":"<uid>"}}}' | jq '.count'
# expect: 0
```

You should see `0`. If a doc lingers, the indexer service either didn't get the
message (check its logs / consumer lag on the NATS subject) or errored while
processing the delete. As a last-resort manual cleanup you can delete directly:

```bash
curl -X DELETE 'http://localhost:9200/resources/_doc/project:<uid>'
curl -X DELETE 'http://localhost:9200/resources/_doc/project_settings:<uid>'
```

## Rollback

The script uses `kv.Delete()` (not `kv.Purge()`), which writes a tombstone and
preserves the full key history in NATS JetStream. You have two recovery paths.

### Option A — Restore from the NATS KV history (no audit file needed)

```bash
# Inspect history — the revision before the tombstone is the value to restore.
nats kv history projects <uid>
nats kv history projects slug/<slug>
nats kv history project-settings <uid>
```

To restore a specific revision directly:

```bash
# Find the last non-deleted revision number from `nats kv history` output, then:
nats kv get projects <uid> --revision <N>   # confirms value
# JetStream does not have a native "rollback to revision N" CLI command.
# Use Option B (from audit file) to put the exact bytes back.
```

### Option B — Restore from the audit JSON file (recommended)

The audit file contains the raw bytes for the base record, slug index, settings
and, when the project had one, formation record. Replace `AUDIT_FILE` and `UID` with real values.

```bash
AUDIT_FILE=./admin-delete-audit-<timestamp>.json

# --- os-tsc ---
UID=a6efa0cd-b8e2-4389-acb7-c4e77518ad39

# 1. Restore projects/<uid>
jq -r --arg u "$UID" '.[] | select(.uid == $u) | .base.value' "$AUDIT_FILE" \
  | base64 -d \
  | nats kv put projects "$UID" -

# 2. Restore projects/slug/<slug>  (slug_kv.key already contains "slug/os-tsc")
SLUG_KEY=$(jq -r --arg u "$UID" '.[] | select(.uid == $u) | .slug_kv.key' "$AUDIT_FILE")
jq -r --arg u "$UID" '.[] | select(.uid == $u) | .slug_kv.value' "$AUDIT_FILE" \
  | base64 -d \
  | nats kv put projects "$SLUG_KEY" -

# 3. Restore project-settings/<uid>
jq -r --arg u "$UID" '.[] | select(.uid == $u) | .settings.value' "$AUDIT_FILE" \
  | base64 -d \
  | nats kv put project-settings "$UID" -

# 4. Restore project-formation/<uid>, only if the project had a formation record
if [ "$(jq -r --arg u "$UID" '.[] | select(.uid == $u) | .formation.found' "$AUDIT_FILE")" = "true" ]; then
  jq -r --arg u "$UID" '.[] | select(.uid == $u) | .formation.value' "$AUDIT_FILE" \
    | base64 -d \
    | nats kv put project-formation "$UID" -
fi
```

Repeat the same block with `UID=108c0a98-79d2-4406-902d-e6682b34cf97` for
`operations-health-sig`.

If the NATS server requires credentials add `--context nats_development` (or
`NATS_USER` / `NATS_PASS` if using explicit flags).

### FGA rollback

After restoring the NATS KV records, republish the FGA access tuples using
`project-cli`. This re-sends `update_access` for the restored project so
fga-sync recreates the OpenFGA relationship tuples:

```bash
go run ./cmd/project-cli sync reindex-projects \
  --project-uid <uid> --force --include-access --update
```

> **Note:** this command publishes `update_access` (re-creates tuples) and is
> correct for restoring a project after a rollback. It is **not** the retry path
> for a failed `delete_access` during a deletion run — use the `nats pub` command
> logged by the script in that case.

### OpenSearch rollback

After restoring the NATS KV records, trigger re-indexing by publishing an
upsert message. The indexer service will re-create the OpenSearch documents.

```bash
# Publish an upsert for the project record — the indexer picks it up.
# Replace <uid> and provide the same JSON payload that was in the KV store.
VALUE=$(jq -r --arg u "a6efa0cd-b8e2-4389-acb7-c4e77518ad39" \
  '.[] | select(.uid == $u) | .base.value' "$AUDIT_FILE" | base64 -d)
nats pub lfx.index.project "{\"action\":\"upserted\",\"data\":$VALUE}"

# And for settings:
SETTINGS=$(jq -r --arg u "a6efa0cd-b8e2-4389-acb7-c4e77518ad39" \
  '.[] | select(.uid == $u) | .settings.value' "$AUDIT_FILE" | base64 -d)
nats pub lfx.index.project_settings "{\"action\":\"upserted\",\"data\":$SETTINGS}"
```

The formation search document carries its own access settings, so do not publish
it by hand. Once the base record, the formation record and the FGA tuples are
restored, the `sync reindex-projects --project-uid <uid> --force --include-access --update`
command from the FGA rollback above republishes it from the restored record,
without writing to it.

Verify with:

```bash
curl -s 'http://localhost:9200/resources/_search' \
  -H 'content-type: application/json' \
  -d '{"query":{"term":{"object_id.keyword":"a6efa0cd-b8e2-4389-acb7-c4e77518ad39"}}}' | jq '.hits.total'
# expect: {"value": 1, ...}
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `--nats-url` | `$NATS_URL` or `nats://localhost:4222` | NATS server URL |
| `--nats-user` | `$NATS_USER` | NATS username (required when server needs auth) |
| `--nats-password` | `$NATS_PASS` | NATS password (required when server needs auth) |
| `--uid` | _required, repeatable_ | Project UID to delete |
| `--dry-run` | `true` | Audit + plan only; no writes. Pass `--dry-run=false` to execute. |
| `--audit-file` | `./admin-delete-audit-<ts>.json` | Path for the rollback JSON file |
| `--sync` | `true` | ~~Synchronous indexer publish~~ Accepted for backwards compatibility; has no effect — indexer publishes are always fire-and-forget |
| `--skip-child-scan` | `false` | Skip scanning child KV buckets (use when children already verified absent) |
| `--cascade-children` | `false` | Also delete child links/folders/documents (default: leave orphaned) |
| `--verbose` | `false` | Verbose logging |
