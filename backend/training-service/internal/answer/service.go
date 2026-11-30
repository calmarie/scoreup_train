package answer

import (
	"context"

	"github.com/calmarie/scoreup_train/backend/training-service/internal/question"
)

type answerSpecReader interface {
	GetAnswerSpec(ctx context.Context, questionID int) (question.AnswerSpec, error)
}

type Service struct {
	repository AnswerRepository
	questions  answerSpecReader
}

func NewService(repository AnswerRepository, questions answerSpecReader) *Service {
	return &Service{repository: repository, questions: questions}
}

func (s *Service) SaveAnswer(ctx context.Context, userAns SubmitAnswerRequest) (Answer, error) {
	spec, err := s.questions.GetAnswerSpec(ctx, userAns.QuestionID)
	if err != nil {
		return Answer{}, err
	}

	flag, err := Check(spec.Type, spec.CorrectAnswer, userAns.Answer)

	if err != nil {
		return Answer{}, err
	}

	res := Answer{
		UserID:     userAns.UserID,
		QuestionID: userAns.QuestionID,
		Answer:     userAns.Answer,
		IsCorrect:  flag,
	}

	return s.repository.SaveAnswer(ctx, res)
}
