package question

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type QuestionRepository interface {
	GetRandomQuestion(ctx context.Context) (Question, error)
	GetQuestionsByFilters(ctx context.Context, filter QuestionFilter) ([]Question, error)
}

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// GetRandomQuestion picks a random active question. Previously solved questions are eligible.
func (r *Repository) GetRandomQuestion(ctx context.Context) (Question, error) {
	const questionQuery = `
		SELECT
			id,
			type,
			difficulty,
			topic,
			skill,
			text,
			image_url,
			options,
			explanation,
			data,
			is_active,
			xp
		FROM questions
		WHERE is_active = TRUE
		ORDER BY RANDOM()
		LIMIT 1;`

	rows, err := r.db.Query(ctx, questionQuery)
	if err != nil {
		return Question{}, questionQueryError("select random question", err)
	}
	question, err := pgx.CollectOneRow(rows, pgx.RowToStructByNameLax[Question])
	if err != nil {
		return Question{}, questionQueryError("select random question", err)
	}

	return question, nil
}

func (r *Repository) GetQuestionsByFilters(ctx context.Context, filter QuestionFilter) ([]Question, error) {
	questionQuery := `
		SELECT
			id,
			type,
			difficulty,
			topic,
			skill,
			text,
			image_url,
			options,
			explanation,
			data,
			is_active,
			xp
		FROM questions
		WHERE is_active = TRUE`

	var args []any

	addFilter := func(condition string, value any) {
		args = append(args, value)
		questionQuery += fmt.Sprintf(condition, len(args))
	}

	if len(filter.Difficulties) > 0 {
		addFilter(" AND difficulty = ANY($%d::int[])", filter.Difficulties)
	}
	if len(filter.Topics) > 0 {
		addFilter(" AND topic = ANY($%d::varchar[])", filter.Topics)
	}
	if len(filter.Types) > 0 {
		addFilter(" AND type = ANY($%d::varchar[])", filter.Types)
	}

	rows, err := r.db.Query(ctx, questionQuery, args...)
	if err != nil {
		return nil, questionQueryError("select questions by filter", err)
	}

	questions, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[Question])

	if err != nil {
		return nil, questionQueryError("select questions by filter", err)
	}

	return questions, nil
}

func questionQueryError(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrQuestionNotFound
	}
	if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		var networkErr net.Error
		var postgresErr *pgconn.PgError
		if errors.As(err, &networkErr) || (errors.As(err, &postgresErr) && postgresUnavailable(postgresErr.Code)) {
			return fmt.Errorf("%s: %w: %w", operation, ErrDatabaseUnavailable, err)
		}
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func (r *Repository) GetAnswerSpec(ctx context.Context, questionID int) (AnswerSpec, error) {
	const query = `SELECT type, correct_answer FROM questions WHERE id = $1`

	var spec AnswerSpec
	if err := r.db.QueryRow(ctx, query, questionID).Scan(&spec.Type, &spec.CorrectAnswer); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AnswerSpec{}, ErrQuestionNotFound
		}
		return AnswerSpec{}, fmt.Errorf("get answer spec: %w", err)
	}
	return spec, nil
}

func postgresUnavailable(code string) bool {
	// Connection errors, insufficient resources, and server shutdown/startup.
	return len(code) >= 2 && (code[:2] == "08" || code[:2] == "53") ||
		code == "57P01" || code == "57P02" || code == "57P03"
}
