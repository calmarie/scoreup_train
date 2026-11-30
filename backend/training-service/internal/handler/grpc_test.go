package handler

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	pb "github.com/calmarie/scoreup_train/backend/gen/training"
	"github.com/calmarie/scoreup_train/backend/training-service/internal/answer"
	"github.com/calmarie/scoreup_train/backend/training-service/internal/question"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type questionRepositoryForGRPC struct {
	value    question.Question
	err      error
	filtered func(question.QuestionFilter) ([]question.Question, error)
}

func (r questionRepositoryForGRPC) GetRandomQuestion(context.Context) (question.Question, error) {
	return r.value, r.err
}

func (r questionRepositoryForGRPC) GetQuestionsByFilters(_ context.Context, filter question.QuestionFilter) ([]question.Question, error) {
	return r.filtered(filter)
}

func TestGRPCGetRandomQuestionMapsServiceResult(t *testing.T) {
	skill := "arithmetic"
	imageURL := "https://example.com/image.png"
	explanation := "add the numbers"
	repo := questionRepositoryForGRPC{value: question.Question{
		ID: 12, Type: "radio", Difficulty: 3, Topic: "math", Skill: &skill,
		Text: "2 + 2?", ImageURL: &imageURL, Options: json.RawMessage(`["3","4"]`),
		Explanation: &explanation, Data: json.RawMessage(`{"source":"test"}`), IsActive: true, XP: 75,
	}}
	srv := NewHandler(question.NewService(repo), nil)

	got, err := srv.GetRandomQuestion(context.Background(), &pb.GetRandomQuestionRequest{})
	if err != nil {
		t.Fatalf("GetRandomQuestion: %v", err)
	}
	want := &pb.GetQuestionReply{Question: []*pb.Question{{
		Id: 12, Type: "radio", Difficulty: 3, Topic: "math", Skill: &skill,
		Text: "2 + 2?", ImageUrl: &imageURL, Options: []byte(`["3","4"]`),
		Explanation: &explanation, Data: []byte(`{"source":"test"}`), IsActive: true, Xp: 75,
	}}}
	if !proto.Equal(got, want) {
		t.Fatalf("GetRandomQuestion() = %v, want %v", got, want)
	}
}

func TestGRPCGetRandomQuestionMapsNotFound(t *testing.T) {
	srv := NewHandler(question.NewService(questionRepositoryForGRPC{err: question.ErrQuestionNotFound}), nil)

	_, err := srv.GetRandomQuestion(context.Background(), &pb.GetRandomQuestionRequest{})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("GetRandomQuestion() code = %v, want %v", status.Code(err), codes.NotFound)
	}
}

func TestGRPCGetQuestionsByFilterMapsRequestAndReply(t *testing.T) {
	wantFilter := question.QuestionFilter{
		Difficulties: []int32{2, 5}, Topics: []string{"Go", "SQL"}, Types: []string{"radio", "text"},
	}
	repo := questionRepositoryForGRPC{filtered: func(filter question.QuestionFilter) ([]question.Question, error) {
		if !reflect.DeepEqual(filter, wantFilter) {
			t.Fatalf("filter = %+v, want %+v", filter, wantFilter)
		}
		return []question.Question{{ID: 5, XP: 50}, {ID: 9, XP: 100}}, nil
	}}
	srv := NewHandler(question.NewService(repo), nil)
	request := &pb.GetQuestionsByFilterRequest{Filter: &pb.QuestionFilter{
		Difficulties: []int32{2, 5}, Topics: []string{"Go", "SQL"}, Types: []string{"radio", "text"},
	}}
	got, err := srv.GetQuestionsByFilter(context.Background(), request)
	if err != nil {
		t.Fatalf("GetQuestionsByFilter: %v", err)
	}
	want := &pb.GetQuestionReply{Question: []*pb.Question{{Id: 5, Xp: 50}, {Id: 9, Xp: 100}}}
	if !proto.Equal(got, want) {
		t.Fatalf("GetQuestionsByFilter() = %v, want %v", got, want)
	}
}

type answerRepositoryForGRPC struct {
	saved     answer.Answer
	createdAt time.Time
	spec      question.AnswerSpec
}

func (r *answerRepositoryForGRPC) GetAnswerSpec(context.Context, int) (question.AnswerSpec, error) {
	return r.spec, nil
}

func (r *answerRepositoryForGRPC) SaveAnswer(_ context.Context, answer answer.Answer) (answer.Answer, error) {
	r.saved = answer
	answer.ID = 19
	answer.XP = 75
	answer.FirstSolve = answer.IsCorrect
	answer.CreatedAt = r.createdAt
	return answer, nil
}

func TestGRPCSaveAnswerMapsRequestAndTimestamp(t *testing.T) {
	createdAt := time.Date(2026, time.November, 14, 12, 30, 45, 123456000, time.UTC)
	repo := &answerRepositoryForGRPC{
		createdAt: createdAt,
		spec:      question.AnswerSpec{Type: "radio", CorrectAnswer: json.RawMessage(`"yes"`)},
	}
	srv := NewHandler(nil, answer.NewService(repo, repo))
	request := &pb.SaveAnswerRequest{UserId: 7, QuestionId: 3, AnswerJson: []byte(`"yes"`)}

	got, err := srv.SaveAnswer(context.Background(), request)
	if err != nil {
		t.Fatalf("SaveAnswer: %v", err)
	}
	want := &pb.SaveAnswerReply{Id: 19, IsCorrect: true, CreatedAt: timestamppb.New(createdAt), Xp: 75, FirstSolve: true}
	if !proto.Equal(got, want) {
		t.Fatalf("SaveAnswer() = %v, want %v", got, want)
	}
	if repo.saved.UserID != 7 || repo.saved.QuestionID != 3 || string(repo.saved.Answer) != `"yes"` {
		t.Fatalf("saved answer = %+v, want user 7, question 3, answer yes", repo.saved)
	}
}

func TestGRPCSaveAnswerMapsFormatErrors(t *testing.T) {
	for _, tt := range []struct {
		name    string
		correct string
		actual  string
		code    codes.Code
	}{
		{"submitted number", `"13"`, `13`, codes.InvalidArgument},
		{"submitted null", `"13"`, `null`, codes.InvalidArgument},
		{"stored number", `13`, `"13"`, codes.Internal},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &answerRepositoryForGRPC{spec: question.AnswerSpec{Type: "text", CorrectAnswer: json.RawMessage(tt.correct)}}
			srv := NewHandler(nil, answer.NewService(repo, repo))
			_, err := srv.SaveAnswer(context.Background(), &pb.SaveAnswerRequest{UserId: 7, QuestionId: 3, AnswerJson: []byte(tt.actual)})
			if status.Code(err) != tt.code {
				t.Fatalf("SaveAnswer error = %v, want %v", err, tt.code)
			}
			if repo.saved.QuestionID != 0 {
				t.Fatalf("unexpected saved answer: %+v", repo.saved)
			}
		})
	}
}
