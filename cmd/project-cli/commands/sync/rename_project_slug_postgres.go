// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package sync

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// committeeSlugTables are the committee service's PostgreSQL tables that carry
// the owning project's slug in a project_slug column (and an updated_at column).
// They mirror the committees and committee-members KV buckets renamed by
// runNATS. verifyCommitteeSlugTables fails the run when the database has a
// table with a project_slug column that is not listed here, so a table the
// committee service adds later is not silently left on the old slug.
var committeeSlugTables = []string{"committees", "committee_members"}

// Values of --committee-postgres.
const (
	committeePostgresAuto = "auto"
	committeePostgresOn   = "on"
	committeePostgresOff  = "off"
)

// committeeSlugDB is the part of the committee PostgreSQL database that the
// rename needs. Narrowing it lets tests exercise the wiring with a small fake.
type committeeSlugDB interface {
	// slugTables lists the tables of the current schema that have a project_slug column.
	slugTables(ctx context.Context) ([]string, error)
	// countSlug counts the rows of table whose project_slug is slug.
	countSlug(ctx context.Context, table, slug string) (int64, error)
	// renameSlug sets project_slug to newSlug and updated_at to at, and takes a
	// new revision from the committee revision sequence, on every row of the
	// given tables whose project_slug is oldSlug, all in one transaction, and
	// returns the number of rows changed per table.
	renameSlug(ctx context.Context, tables []string, oldSlug, newSlug string, at time.Time) (map[string]int64, error)
}

// normalizeCommitteePostgresMode lower-cases and trims the --committee-postgres
// value; empty means auto. Every decision about the mode uses the result, so
// " OFF " behaves as off everywhere.
func normalizeCommitteePostgresMode(mode string) string {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		return committeePostgresAuto
	}
	return mode
}

// resolveCommitteePostgres reports whether the run should rename the slug in
// the committee PostgreSQL database. In auto mode it does when a connection is
// configured (POSTGRES_URL or PGHOST), which is how the committee service
// itself is configured; off skips it, and on requires a connection.
func resolveCommitteePostgres(mode string, configured bool) (bool, error) {
	switch normalizeCommitteePostgresMode(mode) {
	case committeePostgresAuto:
		return configured, nil
	case committeePostgresOn:
		if !configured {
			return false, fmt.Errorf("--committee-postgres=on needs a database connection: set POSTGRES_URL or the PG* variables (PGHOST, PGUSER, PGPASSWORD, PGDATABASE)")
		}
		return true, nil
	case committeePostgresOff:
		return false, nil
	default:
		return false, fmt.Errorf("invalid --committee-postgres %q: use auto, on or off", mode)
	}
}

// committeePostgresConfigured reports whether the environment names a
// committee PostgreSQL database.
func committeePostgresConfigured() bool {
	return strings.TrimSpace(os.Getenv("POSTGRES_URL")) != "" || strings.TrimSpace(os.Getenv("PGHOST")) != ""
}

// pgCommitteeDB is the pgx implementation of committeeSlugDB.
type pgCommitteeDB struct {
	conn *pgx.Conn
}

// connectCommitteePostgres opens the committee database. POSTGRES_URL wins
// when set; otherwise the connection comes from the standard libpq variables
// (PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE, PGSSLMODE, PGSSLROOTCERT).
func connectCommitteePostgres(ctx context.Context) (*pgCommitteeDB, error) {
	cfg, err := pgx.ParseConfig(strings.TrimSpace(os.Getenv("POSTGRES_URL")))
	if err != nil {
		// pgx errors can carry the connection string, so name only the cause.
		return nil, fmt.Errorf("invalid committee PostgreSQL connection settings")
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to the committee PostgreSQL database: %w", err)
	}
	// Name the target, never the credentials, so an operator can see which database
	// auto mode picked up from the environment.
	slog.InfoContext(ctx, "connected to the committee PostgreSQL database", "db_host", cfg.Host, "database", cfg.Database)
	return &pgCommitteeDB{conn: conn}, nil
}

func (d *pgCommitteeDB) Close(ctx context.Context) error { return d.conn.Close(ctx) }

// slugTables reads the system catalogs and not information_schema.columns, which
// only lists the columns of tables the connected role holds a privilege on: with
// a least-privilege role, a new table with a project_slug column and no grants
// would be invisible and the guard in verifyCommitteeSlugTables would pass.
func (d *pgCommitteeDB) slugTables(ctx context.Context) ([]string, error) {
	rows, err := d.conn.Query(ctx,
		`SELECT c.relname
		 FROM pg_catalog.pg_attribute a
		 JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
		 JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = current_schema()
		   AND a.attname = 'project_slug' AND a.attnum > 0 AND NOT a.attisdropped
		   AND c.relkind IN ('r', 'p')
		 ORDER BY c.relname`)
	if err != nil {
		return nil, fmt.Errorf("failed to list the tables with a project_slug column: %w", err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, fmt.Errorf("failed to read a table name: %w", err)
		}
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func (d *pgCommitteeDB) countSlug(ctx context.Context, table, slug string) (int64, error) {
	var n int64
	// table comes from committeeSlugTables, never from input, and is quoted anyway.
	err := d.conn.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()+" WHERE project_slug = $1", slug).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("failed to count the rows of %s: %w", table, err)
	}
	return n, nil
}

func (d *pgCommitteeDB) renameSlug(ctx context.Context, tables []string, oldSlug, newSlug string, at time.Time) (map[string]int64, error) {
	tx, err := d.conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to start the transaction: %w", err)
	}
	// Rollback after a successful Commit is a no-op, so this covers every error return.
	defer tx.Rollback(ctx) //nolint:errcheck

	changed := make(map[string]int64, len(tables))
	for _, table := range tables {
		tag, err := tx.Exec(ctx,
			// revision is the committee service's optimistic-concurrency token: taking a new one
			// makes a write that read the row before the rename conflict instead of putting
			// the old slug back.
			"UPDATE "+pgx.Identifier{table}.Sanitize()+" SET project_slug = $2, updated_at = $3, revision = nextval('committee_revision_seq') WHERE project_slug = $1",
			oldSlug, newSlug, at)
		if err != nil {
			return nil, fmt.Errorf("failed to update %s: %w", table, err)
		}
		changed[table] = tag.RowsAffected()
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit the transaction: %w", err)
	}
	return changed, nil
}

// verifyCommitteeSlugTables checks that the database's tables with a
// project_slug column are exactly committeeSlugTables.
func verifyCommitteeSlugTables(ctx context.Context, db committeeSlugDB) error {
	found, err := db.slugTables(ctx)
	if err != nil {
		return err
	}
	var unknown, missing []string
	for _, t := range found {
		if !slices.Contains(committeeSlugTables, t) {
			unknown = append(unknown, t)
		}
	}
	for _, t := range committeeSlugTables {
		if !slices.Contains(found, t) {
			missing = append(missing, t)
		}
	}
	if len(unknown) > 0 || len(missing) > 0 {
		return fmt.Errorf("the committee database does not have the expected project_slug tables (unknown: %v, missing: %v): "+
			"update committeeSlugTables to match its schema before renaming", unknown, missing)
	}
	return nil
}

// runPostgres renames oldSlug to newSlug in the committee PostgreSQL database.
// In dual-pg and postgres storage modes the committee service reads it and not
// the KV buckets, so a rename that only rewrote KV would leave committees and
// members on the old slug.
func (r *RenameSlugRunner) runPostgres(ctx context.Context, oldSlug, newSlug string, dryRun bool, at time.Time) (renameSlugSummary, error) {
	summary := renameSlugSummary{Store: "postgres", DryRun: dryRun}

	if err := verifyCommitteeSlugTables(ctx, r.committeeDB); err != nil {
		summary.Failed = 1
		return summary, err
	}

	if dryRun {
		for _, table := range committeeSlugTables {
			n, err := r.committeeDB.countSlug(ctx, table, oldSlug)
			if err != nil {
				summary.Failed++
				return summary, err
			}
			slog.InfoContext(ctx, "table scanned", "table", table, "matched", n, "dry_run", true)
			summary.Updated += int(n)
		}
		return summary, nil
	}

	changed, err := r.committeeDB.renameSlug(ctx, committeeSlugTables, oldSlug, newSlug, at)
	if err != nil {
		summary.Failed = 1
		return summary, err
	}
	for _, table := range committeeSlugTables {
		slog.InfoContext(ctx, "table updated", "table", table, "updated", changed[table], "dry_run", false)
		summary.Updated += int(changed[table])
	}
	return summary, nil
}
