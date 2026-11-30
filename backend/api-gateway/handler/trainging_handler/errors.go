package training_handler

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrInvalidRequestBody    = errors.New("invalid request body")
	ErrInvalidAnswerFormat   = errors.New("invalid answer format")
	ErrInvalidQuestionFilter = errors.New("invalid question filter")
	ErrMultipleJSONValues    = errors.New("request body must contain one JSON object")
	ErrRequestBodyTooLarge   = errors.New("request body must not exceed 1 MiB")
	ErrInvalidQuestionID     = errors.New("invalid question id")
	ErrAnswerRequired        = errors.New("answer is required")
	ErrQuestionNotFound      = errors.New("question not found")
	ErrServiceUnavailable    = errors.New("service unavailable")
	ErrGetQuestion           = errors.New("get question error")
	ErrSaveAnswer            = errors.New("save answer error")
)

func decodeGRPCError(err error) error {
	var mapped error
	switch {
	case errors.Is(err, context.Canceled):
		mapped = context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		mapped = context.DeadlineExceeded
	default:
		switch status.Code(err) {
		case codes.Canceled:
			mapped = context.Canceled
		case codes.DeadlineExceeded:
			mapped = context.DeadlineExceeded
		case codes.InvalidArgument:
			mapped = ErrInvalidRequestBody
			if status.Convert(err).Message() == ErrInvalidAnswerFormat.Error() {
				mapped = ErrInvalidAnswerFormat
			}
		case codes.NotFound:
			mapped = ErrQuestionNotFound
		case codes.Unavailable:
			mapped = ErrServiceUnavailable
		}
	}
	if mapped == nil {
		return err
	}
	return fmt.Errorf("%w: %w", mapped, err)
}
