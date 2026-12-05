//go:build integration

package answer

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRepository_SaveAnswer(t *testing.T) {
	ctx := t.Context()
	db := newTestDB(t)
	repo := NewRepository(db)

	const userID int64 = 42

	var questionID int
	if err := db.QueryRow(ctx, `
		INSERT INTO questions (
			type, difficulty, topic, text, options, correct_answer, data
		)
		VALUES (
			'radio', 1, 'test topic', 'test question',
			'["1","2","3","4"]'::jsonb,
			'1'::jsonb,
			'{}'::jsonb
		)
		RETURNING id;
	`).Scan(&questionID); err != nil {
		t.Fatalf("create question: %v", err)
	}

	ans := Answer{
		UserID:     userID,
		QuestionID: questionID,
		Answer:     json.RawMessage(`1`),
		IsCorrect:  true,
	}

	res, err := repo.SaveAnswer(ctx, ans)

	if err != nil {
		t.Fatalf("SaveAnswer: %v", err)
	}

	if res.ID != 1 {
		t.Fatalf("got %v, want %v", res.ID, `1`)
	}
	if res.XP != 100 {
		t.Fatalf("xp = %d, want 100", res.XP)
	}
	if res.Topic != "test topic" || res.Difficulty != 1 {
		t.Fatalf("answer metadata = %q, %d, want test topic, 1", res.Topic, res.Difficulty)
	}

	if res.UserID != userID {
		t.Fatalf("got %d, want %d", res.UserID, userID)
	}

	if res.QuestionID != questionID {
		t.Fatalf("got %d, want %d", res.QuestionID, questionID)
	}

	if !bytes.Equal(res.Answer, json.RawMessage(`1`)) {
		t.Fatalf("got %s, want %s", res.Answer, `1`)
	}

	if !res.IsCorrect {
		t.Fatalf("got %t, want %t", res.IsCorrect, true)
	}

	if !res.FirstSolve {
		t.Fatal("first correct answer was not marked as the first solve")
	}

	repeat, err := repo.SaveAnswer(ctx, ans)
	if err != nil || repeat.FirstSolve || repeat.ID == res.ID {
		t.Fatalf("save repeated answer = %+v, %v", repeat, err)
	}

	ans.UserID++
	ans.IsCorrect = false
	wrong, err := repo.SaveAnswer(ctx, ans)
	if err != nil || wrong.FirstSolve {
		t.Fatalf("save incorrect answer = %+v, %v", wrong, err)
	}
	ans.IsCorrect = true
	correct, err := repo.SaveAnswer(ctx, ans)
	if err != nil || !correct.FirstSolve {
		t.Fatalf("save first correct answer after an incorrect attempt = %+v, %v", correct, err)
	}
}

func newTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()

	databaseURL := os.Getenv("TRAINING_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("set TRAINING_TEST_DATABASE_URL to run the PostgreSQL test")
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
		"000002_remove_user_solved_questions",
		"000003_restore_user_solved_questions",
		"000004_outbox",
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
