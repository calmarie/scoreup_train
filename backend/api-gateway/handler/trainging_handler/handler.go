package training_handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	trainingpb "github.com/calmarie/scoreup_train/backend/gen/training"
)

type Handler struct {
	trainingClient trainingpb.TrainingClient
	logger         *slog.Logger
}

const maxRequestBodyBytes int64 = 1 << 20

func NewHandler(trainingClient trainingpb.TrainingClient, logger *slog.Logger) *Handler {
	return &Handler{trainingClient: trainingClient, logger: logger}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/question/random", h.getRandomQuestion)
	mux.HandleFunc("GET /api/v1/question/questions", h.getQuestionsByFilter)
	mux.HandleFunc("POST /api/v1/question/answer", h.saveAnswer)
}

func (h *Handler) getRandomQuestion(w http.ResponseWriter, r *http.Request) {
	reply, err := h.trainingClient.GetRandomQuestion(r.Context(), &trainingpb.GetRandomQuestionRequest{})
	if err != nil {
		h.handleServiceError(w, r, decodeGRPCError(err), ErrGetQuestion)
		return
	}

	questions := reply.GetQuestion()
	if len(questions) == 0 {
		h.handleServiceError(w, r, ErrQuestionNotFound, ErrGetQuestion)
		return
	}
	h.writeJSON(w, http.StatusOK, questionFromProto(questions[0]))
}

func (h *Handler) getQuestionsByFilter(w http.ResponseWriter, r *http.Request) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		h.handleServiceError(w, r, ErrInvalidQuestionFilter, ErrGetQuestion)
		return
	}
	filter := &trainingpb.QuestionFilter{
		Topics: params["topic"],
		Types:  params["type"],
	}
	for _, value := range params["difficulty"] {
		difficulty, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			h.handleServiceError(w, r, ErrInvalidQuestionFilter, ErrGetQuestion)
			return
		}
		filter.Difficulties = append(filter.Difficulties, int32(difficulty))
	}

	reply, err := h.trainingClient.GetQuestionsByFilter(r.Context(), &trainingpb.GetQuestionsByFilterRequest{Filter: filter})
	if err != nil {
		h.handleServiceError(w, r, decodeGRPCError(err), ErrGetQuestion)
		return
	}
	questions := make([]Question, 0, len(reply.GetQuestion()))
	for _, q := range reply.GetQuestion() {
		questions = append(questions, questionFromProto(q))
	}
	h.writeJSON(w, http.StatusOK, questions)
}

func questionFromProto(q *trainingpb.Question) Question {
	return Question{
		ID:          int(q.Id),
		Type:        q.Type,
		Difficulty:  int(q.Difficulty),
		Topic:       q.Topic,
		Skill:       q.Skill,
		Text:        q.Text,
		ImageURL:    q.ImageUrl,
		Options:     q.Options,
		Explanation: q.Explanation,
		Data:        q.Data,
		IsActive:    q.IsActive,
	}
}

func (h *Handler) saveAnswer(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value("userID").(int64)
	if !ok || userID <= 0 {
		h.writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	var body SubmitAnswerRequest
	if err := decodeJSON(w, r, &body); err != nil {
		h.handleServiceError(w, r, err, ErrSaveAnswer)
		return
	}
	if body.QuestionID <= 0 {
		h.handleServiceError(w, r, ErrInvalidQuestionID, ErrSaveAnswer)
		return
	}
	if len(body.Answer) == 0 {
		h.handleServiceError(w, r, ErrAnswerRequired, ErrSaveAnswer)
		return
	}

	reply, err := h.trainingClient.SaveAnswer(r.Context(), &trainingpb.SaveAnswerRequest{
		UserId:     userID,
		QuestionId: body.QuestionID,
		AnswerJson: body.Answer,
	})
	if err != nil {
		h.handleServiceError(w, r, decodeGRPCError(err), ErrSaveAnswer)
		return
	}

	answer := Answer{
		ID:        reply.Id,
		IsCorrect: reply.IsCorrect,
		CreatedAt: reply.CreatedAt.AsTime(),
	}

	h.writeJSON(w, http.StatusCreated, answer)
}

// decodeJSON expects a single JSON value within 1 MiB and rejects unknown struct fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return requestBodyError(err)
	}
	// A second decode allows trailing whitespace while rejecting another JSON value.
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err != nil {
			return requestBodyError(err)
		}
		return ErrMultipleJSONValues
	}
	return nil
}

func requestBodyError(err error) error {
	var sizeErr *http.MaxBytesError
	if errors.As(err, &sizeErr) {
		return fmt.Errorf("%w: %w", ErrRequestBodyTooLarge, err)
	}
	return fmt.Errorf("%w: %w", ErrInvalidRequestBody, err)
}

func (h *Handler) writeJSON(w http.ResponseWriter, statusCode int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		h.logger.Error("write JSON response", "error", err)
	}
}

func (h *Handler) handleServiceError(w http.ResponseWriter, r *http.Request, err error, fallback error) {
	status, message := http.StatusInternalServerError, fallback.Error()
	switch {
	case errors.Is(err, context.Canceled):
		status, message = http.StatusRequestTimeout, "request canceled"
	case errors.Is(err, context.DeadlineExceeded):
		status, message = http.StatusGatewayTimeout, "request timed out"
	case errors.Is(err, ErrRequestBodyTooLarge):
		status, message = http.StatusRequestEntityTooLarge, ErrRequestBodyTooLarge.Error()
	case errors.Is(err, ErrInvalidRequestBody):
		status, message = http.StatusBadRequest, ErrInvalidRequestBody.Error()
	case errors.Is(err, ErrInvalidAnswerFormat):
		status, message = http.StatusBadRequest, ErrInvalidAnswerFormat.Error()
	case errors.Is(err, ErrInvalidQuestionFilter):
		status, message = http.StatusBadRequest, ErrInvalidQuestionFilter.Error()
	case errors.Is(err, ErrMultipleJSONValues):
		status, message = http.StatusBadRequest, ErrMultipleJSONValues.Error()
	case errors.Is(err, ErrInvalidQuestionID):
		status, message = http.StatusBadRequest, ErrInvalidQuestionID.Error()
	case errors.Is(err, ErrAnswerRequired):
		status, message = http.StatusBadRequest, ErrAnswerRequired.Error()
	case errors.Is(err, ErrQuestionNotFound):
		status, message = http.StatusNotFound, ErrQuestionNotFound.Error()
	case errors.Is(err, ErrServiceUnavailable):
		status, message = http.StatusServiceUnavailable, ErrServiceUnavailable.Error()
	}
	if status >= http.StatusInternalServerError {
		h.logger.ErrorContext(r.Context(), "training request failed",
			"method", r.Method,
			"path", r.URL.Path,
			"error", err,
		)
	}
	h.writeJSON(w, status, map[string]string{"error": message})
}
