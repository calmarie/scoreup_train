//go:build integration

package users

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRepository_CreateUser(t *testing.T) {
	ctx := t.Context()
	db := newTestDB(t)
	repo := NewRepository(db)

	for id := int64(1); id <= 2; id++ {
		telegramID := 100000 + id
		user, err := repo.CreateUser(ctx, telegramID)
		if err != nil {
			t.Fatalf("call CreateUser: %v", err)
		}

		if user.ID != id {
			t.Errorf("id = %d, want %d", user.ID, id)
		}

		if user.TelegramID != telegramID {
			t.Errorf("telegram_id = %d, want %d", user.TelegramID, telegramID)
		}

		if user.CreatedAt.IsZero() {
			t.Error("created_at must contain the creation time")
		}
	}

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := repo.CreateUser(canceledCtx, 100003); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want %v", err, context.Canceled)
	}

	var count int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		t.Fatalf("count created users: %v", err)
	}
	if count != 2 {
		t.Errorf("users count = %d, want %d", count, 2)
	}
}

func TestRepository_GetUserByTelegramID(t *testing.T) {
	ctx := t.Context()
	db := newTestDB(t)
	repo := NewRepository(db)

	const telegramID int64 = 123456789
	var wantID int64
	if err := db.QueryRow(ctx, `
		INSERT INTO users (telegram_id)
		VALUES ($1)
		RETURNING id;`, telegramID).Scan(&wantID); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	user, err := repo.GetUserByTelegramID(ctx, telegramID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	if user.ID != wantID {
		t.Errorf("id = %d, want %d", user.ID, wantID)
	}
	if user.TelegramID != telegramID {
		t.Errorf("telegram_id = %v, want %d", user.TelegramID, telegramID)
	}
	if user.CreatedAt.IsZero() {
		t.Error("created_at must contain the creation time")
	}

	_, err = repo.GetUserByTelegramID(ctx, telegramID+1)
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("error = %v, want %v", err, ErrUserNotFound)
	}
}

func newTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()

	databaseURL := os.Getenv("USER_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("set USER_TEST_DATABASE_URL to run the PostgreSQL test")
	}
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse postgres configuration: %v", err)
	}
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("create postgres pool: %v", err)
	}
	t.Cleanup(db.Close)

	// Keep the migrated tables in this connection's temporary schema.
	if _, err := db.Exec(ctx, "CREATE TEMP TABLE init_session (); SET search_path TO pg_temp"); err != nil {
		t.Fatalf("initialize temporary schema: %v", err)
	}
	for _, name := range []string{
		"000001_init_schema",
		"000002_user_solved_questions",
		"000003_remove_user_solved_questions",
		"000004_remove_user_xp_total",
	} {
		sql, err := os.ReadFile("../../postgres/migrations/" + name + ".up.sql")
		if err != nil {
			t.Fatalf("read migration %s: %v", name, err)
		}
		if _, err := db.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("apply migration %s: %v", name, err)
		}
	}
	return db
}
