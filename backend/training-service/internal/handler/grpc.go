package handler

import (
	"context"
	"errors"

	pb "github.com/calmarie/scoreup_train/backend/gen/training"
	"github.com/calmarie/scoreup_train/backend/training-service/internal/answer"
	"github.com/calmarie/scoreup_train/backend/training-service/internal/question"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	pb.UnimplementedTrainingServer
	questions *question.Service
	answers   *answer.Service
}

func NewHandler(questions *question.Service, answers *answer.Service) *Handler {
	return &Handler{questions: questions, answers: answers}
}

func (s *Handler) GetRandomQuestion(
	ctx context.Context,
	_ *pb.GetRandomQuestionRequest,
) (*pb.GetQuestionReply, error) {
	q, err := s.questions.GetRandomQuestion(ctx)
	if err != nil {
		return nil, toGRPCError(err)
	}

	return &pb.GetQuestionReply{Question: []*pb.Question{questionToProto(q)}}, nil
}

func (s *Handler) GetQuestionsByFilter(
	ctx context.Context,
	req *pb.GetQuestionsByFilterRequest,
) (*pb.GetQuestionReply, error) {
	filter := req.GetFilter()
	questions, err := s.questions.GetQuestionsByFilters(ctx, question.QuestionFilter{
		Difficulties: filter.GetDifficulties(),
		Topics:       filter.GetTopics(),
		Types:        filter.GetTypes(),
	})
	if err != nil {
		return nil, toGRPCError(err)
	}

	reply := &pb.GetQuestionReply{Question: make([]*pb.Question, 0, len(questions))}
	for _, q := range questions {
		reply.Question = append(reply.Question, questionToProto(q))
	}
	return reply, nil
}

func questionToProto(q question.Question) *pb.Question {
	return &pb.Question{
		Id:          int32(q.ID),
		Type:        q.Type,
		Difficulty:  int32(q.Difficulty),
		Topic:       q.Topic,
		Skill:       q.Skill,
		Text:        q.Text,
		ImageUrl:    q.ImageURL,
		Options:     q.Options,
		Explanation: q.Explanation,
		Data:        q.Data,
		IsActive:    q.IsActive,
		Xp:          int32(q.XP),
	}
}

// SaveAnswer returns the question's configured XP even for incorrect or repeated answers.
func (s *Handler) SaveAnswer(
	ctx context.Context,
	req *pb.SaveAnswerRequest,
) (*pb.SaveAnswerReply, error) {

	submit := answer.SubmitAnswerRequest{
		UserID:     req.UserId,
		QuestionID: int(req.QuestionId),
		Answer:     req.AnswerJson,
	}

	ans, err := s.answers.SaveAnswer(ctx, submit)
	if err != nil {
		return nil, toGRPCError(err)
	}

	return &pb.SaveAnswerReply{
		Id:         ans.ID,
		IsCorrect:  ans.IsCorrect,
		CreatedAt:  timestamppb.New(ans.CreatedAt),
		Xp:         int32(ans.XP),
		FirstSolve: ans.FirstSolve,
	}, nil
}

func toGRPCError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "request timed out")
	case errors.Is(err, answer.ErrInvalidAnswerFormat):
		return status.Error(codes.InvalidArgument, answer.ErrInvalidAnswerFormat.Error())
	case errors.Is(err, question.ErrQuestionNotFound):
		return status.Error(codes.NotFound, "question not found")
	case errors.Is(err, question.ErrDatabaseUnavailable):
		return status.Error(codes.Unavailable, "database unavailable")
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
