package migrations_test

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestBaselineMigrationRunner(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not set")
	}
	admin, err := sql.Open("pgx", databaseURL)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })

	files, err := filepath.Glob("*.up.sql")
	require.NoError(t, err)
	latest := 0
	for _, file := range files {
		version, err := strconv.Atoi(strings.SplitN(file, "_", 2)[0])
		require.NoError(t, err)
		latest = max(latest, version)
	}
	require.Greater(t, latest, 201)

	binary := filepath.Join(t.TempDir(), "server")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", binary, "./cmd/server")
	build.Dir = ".."
	output, err := build.CombinedOutput()
	require.NoError(t, err, "%s", output)

	createDatabase := func(t *testing.T, name, template string) string {
		t.Helper()
		query := "CREATE DATABASE " + pq.QuoteIdentifier(name)
		if template != "" {
			query += " TEMPLATE " + pq.QuoteIdentifier(template)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := admin.ExecContext(ctx, query)
		require.NoError(t, err)
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_, err := admin.ExecContext(ctx, "DROP DATABASE "+pq.QuoteIdentifier(name)+" WITH (FORCE)")
			require.NoError(t, err)
		})
		return databaseURLWithName(t, databaseURL, name)
	}
	run := func(t *testing.T, target string, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		command := exec.CommandContext(ctx, binary, append([]string{"migrate"}, args...)...)
		command.Dir = ".."
		command.Env = append(command.Environ(), "DATABASE_URL="+target)
		output, err := command.CombinedOutput()
		require.NoError(t, err, "migration CLI %s: %s", strings.Join(args, " "), output)
		t.Logf("migration CLI %s: %s", strings.Join(args, " "), output)
		return string(output)
	}
	verifyVersion := func(t *testing.T, target string) {
		t.Helper()
		db, err := sql.Open("pgx", target)
		require.NoError(t, err)
		defer func() { require.NoError(t, db.Close()) }()
		var version int
		var dirty bool
		require.NoError(t, db.QueryRow("SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty))
		require.Equal(t, latest, version)
		require.False(t, dirty)
		require.Contains(t, run(t, target, "version"), "Dirty: false")
		for _, table := range []string{"users", "workspaces", "teams", "projects", "issues", "personal_access_tokens"} {
			var exists bool
			require.NoError(t, db.QueryRow("SELECT to_regclass($1) IS NOT NULL", "public."+table).Scan(&exists))
			require.True(t, exists, "expected migrated relation %s", table)
		}
	}

	t.Run("empty database", func(t *testing.T) {
		name := "baseline_empty_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		target := createDatabase(t, name, "")
		run(t, target, "up")
		verifyVersion(t, target)
		run(t, target, "up")
		verifyVersion(t, target)
		db, err := sql.Open("pgx", target)
		require.NoError(t, err)
		defer func() { require.NoError(t, db.Close()) }()
		var version string
		require.NoError(t, db.QueryRow("SHOW server_version").Scan(&version))
		t.Logf("PostgreSQL %s; %d migrations; latest=%d", version, len(files), latest)
	})

	t.Run("populated synthetic copy", func(t *testing.T) {
		template := "baseline_source_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		source := createDatabase(t, template, "")
		expected := func() string {
			migrator, err := migrate.New("file://.", source)
			require.NoError(t, err)
			defer func() {
				sourceErr, dbErr := migrator.Close()
				require.NoError(t, sourceErr)
				require.NoError(t, dbErr)
			}()
			require.NoError(t, migrator.Migrate(201))
			db, err := sql.Open("pgx", source)
			require.NoError(t, err)
			defer func() { require.NoError(t, db.Close()) }()
			insertBaseMigrationFixture(t, db)
			return baselineSnapshot(t, db)
		}()
		name := "baseline_upgrade_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		target := createDatabase(t, name, template)
		run(t, target, "up")
		verifyVersion(t, target)
		db, err := sql.Open("pgx", target)
		require.NoError(t, err)
		defer func() { require.NoError(t, db.Close()) }()
		require.Equal(t, expected, baselineSnapshot(t, db), "migration must preserve both synthetic tenants and their business records")
		t.Logf("synthetic copy upgraded from 201 to %d; two tenants retained", latest)
	})
}

func baselineSnapshot(t *testing.T, db *sql.DB) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var snapshot string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT jsonb_build_object(
		'users', (SELECT jsonb_agg(jsonb_build_array(id,email,name) ORDER BY id) FROM users),
		'workspaces', (SELECT jsonb_agg(jsonb_build_array(id,slug,owner_id) ORDER BY id) FROM workspaces),
		'teams', (SELECT jsonb_agg(jsonb_build_array(id,workspace_id,key) ORDER BY id) FROM teams),
		'projects', (SELECT jsonb_agg(jsonb_build_array(id,workspace_id,name) ORDER BY id) FROM projects),
		'issues', (SELECT jsonb_agg(jsonb_build_array(id,workspace_id,title,project_id,creator_id) ORDER BY id) FROM issues)
	)::text`).Scan(&snapshot))
	return snapshot
}
