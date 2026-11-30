package question

import "context"

type Service struct {
	repository QuestionRepository
}

func NewService(repository QuestionRepository) *Service {
	return &Service{repository: repository}
}

type QuestionService interface {
	GetRandomQuestion(ctx context.Context) (Question, error)
	GetQuestionsByFilters(ctx context.Context, filter QuestionFilter) ([]Question, error)
}

func (s *Service) GetRandomQuestion(ctx context.Context) (Question, error) {
	return s.repository.GetRandomQuestion(ctx)
}

func (s *Service) GetQuestionsByFilters(ctx context.Context, filter QuestionFilter) ([]Question, error) {
	return s.repository.GetQuestionsByFilters(ctx, filter)
}
