package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/config"
	"github.com/lib/pq" // PostgreSQL driver
)

// GetConnectionPoolSettings returns connection pool settings based on environment
func GetConnectionPoolSettings() (maxOpen, maxIdle int, maxLifetime time.Duration) {
	environment := os.Getenv("ENVIRONMENT")

	// Use smaller pools for test environment to conserve connections
	if environment == "test" || os.Getenv("INTEGRATION_TESTS") == "true" {
		return 10, 5, 2 * time.Minute
	}

	// Production settings
	return 25, 25, 20 * time.Minute
}

// GetSystemDSN returns the DSN for the system database
func GetSystemDSN(cfg *config.DatabaseConfig) string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
		cfg.User,
		cfg.Password,
		cfg.Host,
		cfg.Port,
		cfg.DBName,
		cfg.SSLMode,
	)
}

// GetPostgresDSN returns the DSN for connecting to PostgreSQL server without specifying a database
func GetPostgresDSN(cfg *config.DatabaseConfig) string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/postgres?sslmode=%s",
		cfg.User,
		cfg.Password,
		cfg.Host,
		cfg.Port,
		cfg.SSLMode,
	)
}

var legalDB = regexp.MustCompile("^[a-zA-Z0-9_]+$")

// WorkspaceName normalizes legacy names before quoting. Never let PostgreSQL
// silently truncate identifiers, which can alias two different workspaces.
func WorkspaceName(cfg *config.DatabaseConfig, id string) (string, error) {
	name := cfg.Prefix + "_ws_" + strings.ReplaceAll(id, "-", "_")
	if id == "" || len(name) > 63 || !legalDB.MatchString(name) {
		return "", fmt.Errorf("invalid workspace database name")
	}
	return strings.ToLower(name), nil
}

func GetWorkspaceDSN(cfg *config.DatabaseConfig, workspaceID string) string {
	dbName, err := WorkspaceName(cfg, workspaceID)
	if err != nil {
		// Do not return an empty DSN, which the driver treats as local defaults.
		return "invalid-workspace-database"
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
		cfg.User,
		cfg.Password,
		cfg.Host,
		cfg.Port,
		dbName,
		cfg.SSLMode,
	)
}

// ConnectToWorkspace creates a new database connection for a workspace
func ConnectToWorkspace(cfg *config.DatabaseConfig, workspaceID string) (*sql.DB, error) {
	name, err := WorkspaceName(cfg, workspaceID)
	if err != nil {
		return nil, err
	}
	dsn := GetWorkspaceDSN(cfg, workspaceID)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to workspace database: %w", err)
	}

	// Test the connection
	if err := db.Ping(); err != nil {
		_ = db.Close()
		var pg *pq.Error
		if errors.As(err, &pg) && pg.Code == "3D000" {
			return nil, fmt.Errorf("workspace database %q is missing. Restore it from backup before restarting: %w", name, err)
		}
		return nil, fmt.Errorf("failed to ping workspace database: %w", err)
	}

	// Set connection pool settings based on environment
	maxOpen, maxIdle, maxLifetime := GetConnectionPoolSettings()
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(maxLifetime)
	db.SetConnMaxIdleTime(maxLifetime / 2)

	return db, nil
}

// EnsureWorkspaceDatabaseExists is only for explicit workspace creation.
func EnsureWorkspaceDatabaseExists(cfg *config.DatabaseConfig, workspaceID string) error {
	dbName, err := WorkspaceName(cfg, workspaceID)
	if err != nil {
		return err
	}
	// Connect to PostgreSQL server without specifying a database
	pgDSN := GetPostgresDSN(cfg)
	db, err := sql.Open("postgres", pgDSN)
	if err != nil {
		return fmt.Errorf("failed to connect to PostgreSQL server: %w", err)
	}
	defer func() { _ = db.Close() }()

	// Test the connection
	if err := db.Ping(); err != nil {
		return fmt.Errorf("failed to ping PostgreSQL server: %w", err)
	}

	// Check if database exists
	var exists bool
	query := "SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)"
	err = db.QueryRow(query, dbName).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check if database exists: %w", err)
	}

	if !exists {
		if cfg.ExpectExisting {
			return fmt.Errorf("DB_EXPECT_EXISTING: restore workspace database %q before proceeding", dbName)
		}
		if _, err = db.Exec("CREATE DATABASE " + pq.QuoteIdentifier(dbName)); err != nil {
			return fmt.Errorf("cannot provision workspace database %q: %w", dbName, err)
		}
	}
	tenant, err := ConnectToWorkspace(cfg, workspaceID)
	if err != nil {
		return err
	}
	defer tenant.Close()
	created, err := SetupEmptyWorkspace(context.Background(), tenant)
	if err != nil {
		return fmt.Errorf("initialize %q: %w", dbName, err)
	}
	if !created {
		return fmt.Errorf("database %q contains existing tables. Choose a different workspace ID or restore its original workspace registration", dbName)
	}
	return nil
}

// SetupEmptyWorkspace initializes a completely blank database in a single transaction.
// Existing schemas are left to the migration manager.
func SetupEmptyWorkspace(ctx context.Context, db *sql.DB) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(738452901)"); err != nil {
		return false, err
	}
	var occupied bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname !~ '^pg_' AND c.relkind IN ('r','p','f','v','m'))`).Scan(&occupied)
	if err != nil || occupied {
		return false, err
	}
	if err = initializeSchema(tx); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func WithStartupLock(ctx context.Context, db *sql.DB, run func() error) error {
	guard, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer guard.Rollback()
	if _, err = guard.ExecContext(ctx, "SELECT pg_advisory_xact_lock(738452902)"); err != nil {
		return err
	}
	return run()
}

func EnsureSystemDatabaseExists(dsn string, dbName string) error {
	return CheckSystemDatabase(dsn, dbName, false)
}

func SupportedPostgres(version int) error {
	if version < 170000 {
		return fmt.Errorf("PostgreSQL 17 or newer required, found %d.%d", version/10000, version%10000)
	}
	return nil
}

func CheckSystemDatabase(dsn, dbName string, expectExisting bool) error {
	// Connect to PostgreSQL server without specifying a database
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("failed to connect to PostgreSQL server: %w", err)
	}
	defer func() { _ = db.Close() }()

	// Test the connection
	if err := db.Ping(); err != nil {
		return fmt.Errorf("failed to ping PostgreSQL server: %w", err)
	}

	// Check if database exists
	var exists bool
	query := "SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)"
	err = db.QueryRow(query, dbName).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check if database exists: %w", err)
	}

	var version int
	if err = db.QueryRow("SHOW server_version_num").Scan(&version); err != nil {
		return fmt.Errorf("read PostgreSQL version: %w", err)
	}
	if err = SupportedPostgres(version); err != nil {
		return err
	}
	if !exists && expectExisting {
		return fmt.Errorf("DB_EXPECT_EXISTING: system database %q is missing", dbName)
	}
	// Create database if it doesn't exist
	if !exists {
		if dbName == "" || len(dbName) > 63 || strings.ContainsRune(dbName, 0) {
			return fmt.Errorf("invalid system database name")
		}
		createDBQuery := "CREATE DATABASE " + pq.QuoteIdentifier(dbName)
		_, err = db.Exec(createDBQuery)
		if err != nil {
			return fmt.Errorf("failed to create system database: %w", err)
		}
	}

	return nil
}
