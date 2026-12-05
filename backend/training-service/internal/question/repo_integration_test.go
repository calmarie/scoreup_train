//go:build integration

package question

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRepository_GetRandomQuestion(t *testing.T) {
	ctx := t.Context()
	db := newTestDB(t)
	repo := NewRepository(db)

	const testData = `INSERT INTO questions (
		type, difficulty, topic, skill, text, options, correct_answer, explanation, data
		)
		VALUES
		(
		'radio',
		1,
		'тест топик',
		'тест скилл',
		'тест текст вопроса',
		'["1","2","3","4"]'::jsonb,
		'1'::jsonb,
		'тест обьяснение',
		'{"addition":"какие-то доп данные"}'::jsonb
		)`

	_, err := db.Exec(ctx, testData)
	if err != nil {
		t.Fatalf("insert test data: %v", err)
	}

	question, err := repo.GetRandomQuestion(ctx)
	if err != nil {
		t.Fatalf("call GetRandomQuestion: %v", err)
	}

	if question.ID != 1 {
		t.Errorf("id = %d, want %d", question.ID, 1)
	}
	if question.XP != 100 {
		t.Errorf("xp = %d, want 100", question.XP)
	}

	if question.Type != "radio" {
		t.Errorf("type = %q, want %q", question.Type, "radio")
	}

	if question.Difficulty != 1 {
		t.Errorf("difficulty = %d, want %d", question.Difficulty, 1)
	}

	if question.Topic != "тест топик" {
		t.Errorf("topic = %q, want %q", question.Topic, "тест топик")
	}

	if question.Skill == nil {
		t.Errorf("skill = nil, want %q", "тест скилл")
	} else if *question.Skill != "тест скилл" {
		t.Errorf("skill = %q, want %q", *question.Skill, "тест скилл")
	}

	if question.Text != "тест текст вопроса" {
		t.Errorf("text = %q, want %q", question.Text, "тест текст вопроса")
	}

	if question.ImageURL != nil {
		t.Errorf("image_url = %q, want nil", *question.ImageURL)
	}

	var options []string
	err = json.Unmarshal(question.Options, &options)
	if err != nil {
		t.Fatalf("decode options: %v", err)
	}

	if !reflect.DeepEqual(options, []string{"1", "2", "3", "4"}) {
		t.Errorf("options = %q, want %q", options, []string{"1", "2", "3", "4"})
	}

	if question.Explanation == nil {
		t.Errorf("explanation = nil, want %q", "тест обьяснение")
	} else if *question.Explanation != "тест обьяснение" {
		t.Errorf("explanation = %q, want %q", *question.Explanation, "тест обьяснение")
	}

	var data map[string]string
	err = json.Unmarshal(question.Data, &data)
	if err != nil {
		t.Fatalf("decode data: %v", err)
	}

	if !reflect.DeepEqual(data, map[string]string{"addition": "какие-то доп данные"}) {
		t.Errorf("data = %v, want %v", data, map[string]string{"addition": "какие-то доп данные"})
	}

	if question.IsActive != true {
		t.Errorf("is_active = %t, want %t", question.IsActive, true)
	}
}

func TestRepository_GetRandomQuestion_NotFound(t *testing.T) {
	ctx := t.Context()
	db := newTestDB(t)
	repo := NewRepository(db)

	_, err := repo.GetRandomQuestion(ctx)
	if !errors.Is(err, ErrQuestionNotFound) {
		t.Fatalf("expected ErrQuestionNotFound, got %v", err)
	}
}

func TestRepository_GetQuestionsByFilters(t *testing.T) {
	ctx := t.Context()
	db := newTestDB(t)
	repo := NewRepository(db)

	_, err := db.Exec(ctx, `
		INSERT INTO questions (type, difficulty, topic, text, correct_answer, is_active)
		VALUES
			('radio', 2, 'Go', 'match', '1', TRUE),
			('radio', 4, 'Go', 'wrong difficulty', '1', TRUE),
			('radio', 2, 'Python', 'wrong topic', '1', TRUE),
			('text', 2, 'Go', 'wrong type', '1', TRUE),
			('radio', 2, 'Go', 'inactive', '1', FALSE)
	`)
	if err != nil {
		t.Fatalf("insert test data: %v", err)
	}
	questions, err := repo.GetQuestionsByFilters(ctx, QuestionFilter{
		Difficulties: []int32{2}, Topics: []string{"SQL", "Go"}, Types: []string{"radio"},
	})
	if err != nil {
		t.Fatalf("GetQuestionsByFilters: %v", err)
	}
	if len(questions) != 1 || questions[0].Text != "match" {
		t.Fatalf("questions = %+v, want one matching active question", questions)
	}
}

func TestRepository_GetAnswerSpec(t *testing.T) {
	ctx := t.Context()
	db := newTestDB(t)
	repo := NewRepository(db)

	const testData = `INSERT INTO questions (
		type, difficulty, topic, skill, text, options, correct_answer, explanation, data
		)
		VALUES
		(
		'radio',
		1,
		'тест топик',
		'тест скилл',
		'тест текст вопроса',
		'["1","2","3","4"]'::jsonb,
		'1'::jsonb,
		'тест обьяснение',
		'{"addition":"какие-то доп данные"}'::jsonb
		)`

	_, err := db.Exec(ctx, testData)
	if err != nil {
		t.Fatalf("insert test data: %v", err)
	}

	spec, err := repo.GetAnswerSpec(ctx, 1)
	if err != nil {
		t.Fatalf("GetAnswerSpec: %v", err)
	}
	if spec.Type != "radio" {
		t.Fatalf("question type = %q, want radio", spec.Type)
	}

	var got int
	if err := json.Unmarshal(spec.CorrectAnswer, &got); err != nil {
		t.Fatalf("decode correct answer: %v", err)
	}

	if got != 1 {
		t.Fatalf("correct answer = %d, want 1", got)
	}
}

func TestRepository_GetAnswerSpec_NotFound(t *testing.T) {
	ctx := t.Context()
	db := newTestDB(t)
	repo := NewRepository(db)

	_, err := repo.GetAnswerSpec(ctx, 999999)
	if !errors.Is(err, ErrQuestionNotFound) {
		t.Fatalf("error = %v, want ErrQuestionNotFound", err)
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
