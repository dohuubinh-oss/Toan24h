package handlers_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	gormpg "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func openIsolatedOrLocalHandlerTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		dsn = "host=localhost user=admin password=secretpassword dbname=toan24h_test port=5432 sslmode=disable TimeZone=Asia/Ho_Chi_Minh"
	}

	if db, err := gorm.Open(gormpg.Open(dsn), &gorm.Config{}); err == nil {
		if sqlDB, err := db.DB(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			pingErr := sqlDB.PingContext(ctx)
			cancel()
			if pingErr == nil {
				t.Cleanup(func() { _ = sqlDB.Close() })
				return db
			}
			_ = sqlDB.Close()
		}
	}

	ctx := context.Background()
	pgContainer, err := postgres.RunContainer(ctx,
		testcontainers.WithImage("postgres:15-alpine"),
		postgres.WithDatabase("toan24h_test"),
		postgres.WithUsername("admin"),
		postgres.WithPassword("secretpassword"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		t.Skipf("Skipping integration test: Postgres and Docker unavailable (%v)", err)
		return nil
	}

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgContainer.Terminate(context.Background())
		t.Fatalf("Failed to get postgres connection string: %v", err)
	}

	db, err := gorm.Open(gormpg.Open(connStr), &gorm.Config{})
	if err != nil {
		_ = pgContainer.Terminate(context.Background())
		t.Fatalf("Failed to open testcontainers postgres: %v", err)
	}

	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() {
			_ = sqlDB.Close()
			_ = pgContainer.Terminate(context.Background())
		})
	} else {
		t.Cleanup(func() {
			_ = pgContainer.Terminate(context.Background())
		})
	}
	return db
}

func TestOpenIsolatedOrLocalHandlerTestDB_FallbackWhenLocalUnreachable(t *testing.T) {
	t.Setenv("TEST_DB_DSN", "host=127.0.0.1 user=invalid password=invalid dbname=missing port=59999 sslmode=disable connect_timeout=1")
	db := openIsolatedOrLocalHandlerTestDB(t)
	if db == nil {
		return // Skipped when docker daemon is inaccessible
	}
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Ping())
}
