package log_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"goempty/pkg/log"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestGORMLogger(t *testing.T) {
	entries := defaultLogEntries(t, "gorm")
	wantMessages := []string{
		"[rows:1] SELECT 'slow'",
		"[rows:-] SELECT 'missing'",
		"[rows:0] SELECT 'mysql debug'",
		"[rows:0] SELECT ? AS filtered",
		"[rows:0] SELECT 'postgres debug'",
		"[rows:0] SELECT $1",
	}
	if len(entries) != len(wantMessages) {
		t.Fatalf("got %d entries, want %d: %+v", len(entries), len(wantMessages), entries)
	}
	if !strings.Contains(entries[0].Message, "SLOW SQL >= 200ms") ||
		!strings.Contains(entries[1].Message, "record not found") ||
		strings.Contains(entries[1].Message, "SLOW SQL") {
		t.Fatalf("unexpected slow and failed query messages: %+v", entries[:2])
	}
	for i, want := range wantMessages {
		entry := entries[i]
		if entry.Level != "info" || entry.RequestID == nil || *entry.RequestID != "gorm-request" ||
			!strings.Contains(entry.Message, "gorm_test.go:") || !strings.Contains(entry.Message, want) ||
			strings.Contains(entry.Message, "hidden-bind-value") {
			t.Errorf("entry %d: got %+v, want %q with request ID at info level", i, entry, want)
		}
	}
}

func TestGORMLoggerFiltersTrace(t *testing.T) {
	configured := &log.GORMLogger{
		LogLevel:                  logger.Warn,
		IgnoreRecordNotFoundError: true,
	}
	begin := time.Now().Add(-time.Second)
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "slow logging disabled"},
		{name: "wrapped record not found ignored", err: fmt.Errorf("find user: %w", gorm.ErrRecordNotFound)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configured.Trace(t.Context(), begin, func() (string, int64) {
				t.Fatal("formatted a query that should be filtered")
				return "", 0
			}, tc.err)
		})
	}
}

func runGORMLoggerTest(t *testing.T) {
	ctx := context.WithValue(t.Context(), "request_id", "gorm-request")
	gormLogger := log.NewGORMLogger(logger.Warn)
	gormLogger.Trace(ctx, time.Now(), func() (string, int64) {
		t.Fatal("formatted a fast successful query at Warn")
		return "", 0
	}, nil)
	begin := time.Now().Add(-300 * time.Millisecond)
	gormLogger.Trace(ctx, begin, func() (string, int64) {
		return "SELECT 'slow'", 1
	}, nil)
	gormLogger.Trace(ctx, begin, func() (string, int64) {
		return "SELECT 'missing'", -1
	}, gorm.ErrRecordNotFound)

	for _, tc := range []struct {
		name    string
		dialect gorm.Dialector
	}{
		{
			name: "mysql",
			dialect: mysql.New(mysql.Config{
				DSN:                       "test:test@tcp(127.0.0.1:3306)/test",
				SkipInitializeWithVersion: true,
			}),
		},
		{
			name:    "postgres",
			dialect: postgres.Open("host=127.0.0.1 user=test dbname=test sslmode=disable"),
		},
	} {
		handle, err := gorm.Open(tc.dialect, &gorm.Config{
			Logger:               gormLogger,
			DryRun:               true,
			DisableAutomaticPing: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		pool, err := handle.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := pool.Close(); err != nil {
				t.Error(err)
			}
		})
		handle = handle.WithContext(ctx)
		if err := handle.Debug().Exec("SELECT ?", tc.name+" debug").Error; err != nil {
			t.Fatal(err)
		}
		if err := handle.Exec("SELECT ?", tc.name+" quiet").Error; err != nil {
			t.Fatal(err)
		}
		parameterized := &log.GORMLogger{LogLevel: logger.Warn, ParameterizedQueries: true}
		filtered := handle.Session(&gorm.Session{Logger: parameterized}).Debug()
		if err := filtered.Exec("SELECT ? AS filtered", "hidden-bind-value").Error; err != nil {
			t.Fatal(err)
		}
	}
}
