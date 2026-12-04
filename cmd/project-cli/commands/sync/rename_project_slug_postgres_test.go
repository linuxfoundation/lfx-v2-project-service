// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package sync

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCommitteeDB is an in-memory committeeSlugDB that records what the runner
// asked of it.
type fakeCommitteeDB struct {
	tables    []string
	rows      map[string]int64
	listErr   error
	countErr  error
	renameErr error

	renamed   bool
	renameAt  time.Time
	renameTo  string
	renameIn  []string
	countedIn []string
}

func newFakeCommitteeDB() *fakeCommitteeDB {
	return &fakeCommitteeDB{
		tables: append([]string(nil), committeeSlugTables...),
		rows:   map[string]int64{"committees": 1, "committee_members": 3},
	}
}

func (f *fakeCommitteeDB) slugTables(context.Context) ([]string, error) { return f.tables, f.listErr }

func (f *fakeCommitteeDB) countSlug(_ context.Context, table, _ string) (int64, error) {
	f.countedIn = append(f.countedIn, table)
	return f.rows[table], f.countErr
}

func (f *fakeCommitteeDB) renameSlug(_ context.Context, tables []string, _, newSlug string, at time.Time) (map[string]int64, error) {
	if f.renameErr != nil {
		return nil, f.renameErr
	}
	f.renamed, f.renameAt, f.renameTo, f.renameIn = true, at, newSlug, tables
	return f.rows, nil
}

func TestNormalizeCommitteePostgresMode(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", committeePostgresAuto},
		{"  ", committeePostgresAuto},
		{"auto", committeePostgresAuto},
		{"OFF", committeePostgresOff},
		{" Off ", committeePostgresOff},
		{"On", committeePostgresOn},
		{"maybe", "maybe"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			assert.Equal(t, tt.want, normalizeCommitteePostgresMode(tt.in))
		})
	}
}

func TestResolveCommitteePostgres(t *testing.T) {
	tests := []struct {
		name       string
		mode       string
		configured bool
		want       bool
		wantErr    string
	}{
		{"auto without a connection skips", "auto", false, false, ""},
		{"auto with a connection runs", "auto", true, true, ""},
		{"empty means auto", "", true, true, ""},
		{"mode is case and space insensitive", " ON ", true, true, ""},
		{"on without a connection fails", "on", false, false, "needs a database connection"},
		{"off skips even when configured", "off", true, false, ""},
		{"unknown mode fails", "maybe", true, false, `invalid --committee-postgres "maybe"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveCommitteePostgres(tt.mode, tt.configured)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCommitteePostgresConfigured(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"nothing set", nil, false},
		{"blank values do not count", map[string]string{"POSTGRES_URL": "  ", "PGHOST": ""}, false},
		{"POSTGRES_URL", map[string]string{"POSTGRES_URL": "postgres://db.example.com/committee"}, true},
		{"PGHOST", map[string]string{"PGHOST": "db.example.com"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("POSTGRES_URL", "")
			t.Setenv("PGHOST", "")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			assert.Equal(t, tt.want, committeePostgresConfigured())
		})
	}
}

func TestVerifyCommitteeSlugTables(t *testing.T) {
	tests := []struct {
		name    string
		tables  []string
		listErr error
		wantErr string
	}{
		{"exactly the known tables", []string{"committee_members", "committees"}, nil, ""},
		{"a table the tool does not know", []string{"committees", "committee_members", "committee_links"}, nil, "unknown: [committee_links]"},
		{"a known table that is missing", []string{"committees"}, nil, "missing: [committee_members]"},
		{"the lookup fails", nil, errors.New("connection reset"), "connection reset"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := newFakeCommitteeDB()
			db.tables, db.listErr = tt.tables, tt.listErr
			err := verifyCommitteeSlugTables(context.Background(), db)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestRenameSlugRunner_runPostgres(t *testing.T) {
	at := time.Date(2026, 12, 2, 17, 17, 41, 995717000, time.UTC)

	t.Run("dry run counts the rows and changes nothing", func(t *testing.T) {
		db := newFakeCommitteeDB()
		r := (&RenameSlugRunner{}).WithCommitteePostgres(db)

		summary, err := r.runPostgres(context.Background(), "old-slug", "new-slug", true, at)

		require.NoError(t, err)
		assert.False(t, db.renamed)
		assert.Equal(t, committeeSlugTables, db.countedIn)
		assert.Equal(t, 4, summary.Updated)
		assert.Equal(t, "postgres", summary.Store)
		assert.True(t, summary.DryRun)
	})

	t.Run("apply renames every table with the run time", func(t *testing.T) {
		db := newFakeCommitteeDB()
		r := (&RenameSlugRunner{}).WithCommitteePostgres(db)

		summary, err := r.runPostgres(context.Background(), "old-slug", "new-slug", false, at)

		require.NoError(t, err)
		assert.True(t, db.renamed)
		assert.Equal(t, committeeSlugTables, db.renameIn)
		assert.Equal(t, "new-slug", db.renameTo)
		assert.Equal(t, at, db.renameAt)
		assert.Equal(t, 4, summary.Updated)
	})

	t.Run("an unexpected schema stops before anything is written", func(t *testing.T) {
		db := newFakeCommitteeDB()
		db.tables = []string{"committees", "committee_members", "committee_links"}
		r := (&RenameSlugRunner{}).WithCommitteePostgres(db)

		summary, err := r.runPostgres(context.Background(), "old-slug", "new-slug", false, at)

		require.Error(t, err)
		assert.False(t, db.renamed)
		assert.Equal(t, 1, summary.Failed)
	})

	t.Run("a count failure is reported", func(t *testing.T) {
		db := newFakeCommitteeDB()
		db.countErr = errors.New("permission denied")
		r := (&RenameSlugRunner{}).WithCommitteePostgres(db)

		summary, err := r.runPostgres(context.Background(), "old-slug", "new-slug", true, at)

		require.ErrorContains(t, err, "permission denied")
		assert.Equal(t, 1, summary.Failed)
	})

	t.Run("an update failure is reported", func(t *testing.T) {
		db := newFakeCommitteeDB()
		db.renameErr = errors.New("deadlock detected")
		r := (&RenameSlugRunner{}).WithCommitteePostgres(db)

		summary, err := r.runPostgres(context.Background(), "old-slug", "new-slug", false, at)

		require.ErrorContains(t, err, "deadlock detected")
		assert.Equal(t, 1, summary.Failed)
	})
}

// newTestCommitteeDB opens a connection scoped to a schema of its own, holding the
// committee tables and revision sequence with a row set the tests share. It skips
// the test when TEST_DATABASE_URL is not set.
func newTestCommitteeDB(t *testing.T) (*pgCommitteeDB, *pgx.Conn) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close(ctx) })

	schema := fmt.Sprintf("slugtest_%d", time.Now().UnixNano())
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") })

	cfg, err := pgx.ParseConfig(url)
	require.NoError(t, err)
	cfg.RuntimeParams["search_path"] = schema
	conn, err := pgx.ConnectConfig(ctx, cfg)
	require.NoError(t, err)
	db := &pgCommitteeDB{conn: conn}
	t.Cleanup(func() { _ = db.Close(ctx) })

	_, err = conn.Exec(ctx, "CREATE SEQUENCE committee_revision_seq START 1000")
	require.NoError(t, err)
	for _, table := range committeeSlugTables {
		_, err = conn.Exec(ctx, "CREATE TABLE "+table+" (uid text PRIMARY KEY, project_slug text NOT NULL, "+
			"revision bigint NOT NULL DEFAULT nextval('committee_revision_seq'), updated_at timestamptz NOT NULL)")
		require.NoError(t, err)
	}
	before := time.Date(2026, 4, 17, 4, 1, 19, 285049000, time.UTC)
	_, err = conn.Exec(ctx, `INSERT INTO committees (uid, project_slug, updated_at) VALUES ('c-1','old-slug',$1),('c-2','other-slug',$1)`, before)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `INSERT INTO committee_members (uid, project_slug, updated_at) VALUES ('m-1','old-slug',$1),('m-2','old-slug',$1),('m-3','other-slug',$1)`, before)
	require.NoError(t, err)
	return db, conn
}

func TestPgCommitteeDB_slugTables(t *testing.T) {
	ctx := context.Background()

	t.Run("finds the tables with a project_slug column", func(t *testing.T) {
		db, _ := newTestCommitteeDB(t)

		tables, err := db.slugTables(ctx)

		require.NoError(t, err)
		assert.Equal(t, []string{"committee_members", "committees"}, tables)
		require.NoError(t, verifyCommitteeSlugTables(ctx, db))
	})

	t.Run("sees a table the connected role has no grants on", func(t *testing.T) {
		db, conn := newTestCommitteeDB(t)
		role := fmt.Sprintf("slugtest_role_%d", time.Now().UnixNano())
		var schema string
		require.NoError(t, conn.QueryRow(ctx, "SELECT current_schema()").Scan(&schema))

		// A table the committee service might add later, which the restricted role cannot read.
		for _, stmt := range []string{
			"CREATE TABLE committee_links (uid text PRIMARY KEY, project_slug text NOT NULL)",
			"CREATE ROLE " + role + " NOLOGIN",
			"GRANT USAGE ON SCHEMA " + schema + " TO " + role,
			"GRANT SELECT, UPDATE ON committees, committee_members TO " + role,
		} {
			_, err := conn.Exec(ctx, stmt)
			require.NoError(t, err, stmt)
		}
		t.Cleanup(func() {
			_, _ = conn.Exec(ctx, "RESET ROLE")
			_, _ = conn.Exec(ctx, "DROP OWNED BY "+role)
			_, _ = conn.Exec(ctx, "DROP ROLE "+role)
		})
		_, err := conn.Exec(ctx, "SET ROLE "+role)
		require.NoError(t, err)

		// information_schema.columns would not list committee_links for this role.
		tables, err := db.slugTables(ctx)

		require.NoError(t, err)
		assert.Equal(t, []string{"committee_links", "committee_members", "committees"}, tables)
		require.ErrorContains(t, verifyCommitteeSlugTables(ctx, db), "unknown: [committee_links]")
	})
}

func TestPgCommitteeDB_countSlug(t *testing.T) {
	db, _ := newTestCommitteeDB(t)
	ctx := context.Background()

	n, err := db.countSlug(ctx, "committee_members", "old-slug")
	require.NoError(t, err)
	assert.EqualValues(t, 2, n)

	n, err = db.countSlug(ctx, "committee_members", "no-such-slug")
	require.NoError(t, err)
	assert.Zero(t, n)
}

func TestPgCommitteeDB_renameSlug(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 12, 2, 17, 17, 41, 995717000, time.UTC)

	t.Run("renames only the matching rows, stamps updated_at and takes a new revision", func(t *testing.T) {
		db, conn := newTestCommitteeDB(t)
		var oldRevision int64
		require.NoError(t, conn.QueryRow(ctx, "SELECT revision FROM committee_members WHERE uid='m-1'").Scan(&oldRevision))

		changed, err := db.renameSlug(ctx, committeeSlugTables, "old-slug", "new-slug", at)

		require.NoError(t, err)
		assert.EqualValues(t, 1, changed["committees"])
		assert.EqualValues(t, 2, changed["committee_members"])

		var slug string
		var revision int64
		var updated time.Time
		require.NoError(t, conn.QueryRow(ctx, "SELECT project_slug, revision, updated_at FROM committee_members WHERE uid='m-1'").Scan(&slug, &revision, &updated))
		assert.Equal(t, "new-slug", slug)
		assert.Greater(t, revision, oldRevision, "a write holding the old revision must now conflict")
		assert.True(t, updated.Equal(at), "updated_at %s, want %s", updated, at)

		var otherRevision int64
		require.NoError(t, conn.QueryRow(ctx, "SELECT project_slug, revision, updated_at FROM committee_members WHERE uid='m-3'").Scan(&slug, &otherRevision, &updated))
		assert.Equal(t, "other-slug", slug, "a row on another slug is left alone")
		assert.Less(t, otherRevision, revision, "and keeps its revision")
		assert.False(t, updated.Equal(at), "and its updated_at")
	})

	t.Run("a second run finds nothing to change", func(t *testing.T) {
		db, _ := newTestCommitteeDB(t)
		_, err := db.renameSlug(ctx, committeeSlugTables, "old-slug", "new-slug", at)
		require.NoError(t, err)

		changed, err := db.renameSlug(ctx, committeeSlugTables, "old-slug", "new-slug", time.Now())

		require.NoError(t, err)
		assert.Zero(t, changed["committees"]+changed["committee_members"])
	})

	t.Run("a failing table rolls the whole transaction back", func(t *testing.T) {
		db, conn := newTestCommitteeDB(t)

		_, err := db.renameSlug(ctx, []string{"committees", "no_such_table"}, "old-slug", "new-slug", at)

		require.Error(t, err)
		var slug string
		require.NoError(t, conn.QueryRow(ctx, "SELECT project_slug FROM committees WHERE uid='c-1'").Scan(&slug))
		assert.Equal(t, "old-slug", slug, "the first table's update is rolled back")
	})
}

func TestConnectCommitteePostgres(t *testing.T) {
	t.Run("POSTGRES_URL is used when set", func(t *testing.T) {
		url := os.Getenv("TEST_DATABASE_URL")
		if url == "" {
			t.Skip("TEST_DATABASE_URL is not set")
		}
		t.Setenv("POSTGRES_URL", url)
		ctx := context.Background()

		db, err := connectCommitteePostgres(ctx)

		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close(ctx) })
		assert.NoError(t, db.conn.Ping(ctx))
	})

	t.Run("an invalid URL fails without echoing it", func(t *testing.T) {
		// Built with url.URL so secret scanners do not flag the fake credentials as a connection string.
		const password = "not-a-real-password"
		bad := url.URL{Scheme: "postgres", User: url.UserPassword("first-last", password), Host: "db.example.com:notaport", Path: "/committee"}
		t.Setenv("POSTGRES_URL", bad.String())

		_, err := connectCommitteePostgres(context.Background())

		require.Error(t, err)
		assert.NotContains(t, err.Error(), password)
	})
}
