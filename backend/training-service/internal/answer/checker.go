package answer

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

var (
	ErrUnsupportedType            = errors.New("unsupported question type")
	ErrInvalidAnswerFormat        = errors.New("invalid answer format")
	errInvalidCorrectAnswerFormat = errors.New("invalid correct answer format")
)

func Check(
	questionType string,
	correct json.RawMessage,
	actual json.RawMessage,
) (bool, error) {
	switch questionType {
	case "radio":
		return checkRadio(correct, actual)

	case "checkbox":
		return checkCheckbox(correct, actual)

	case "text":
		return checkText(correct, actual)

	case "code":
		return false, ErrUnsupportedType

	default:
		return false, ErrUnsupportedType
	}
}

func checkRadio(
	correct json.RawMessage,
	actual json.RawMessage,
) (bool, error) {
	var correctValue string
	var actualValue string

	if err := json.Unmarshal(correct, &correctValue); err != nil {
		return false, errInvalidCorrectAnswerFormat
	}

	if err := json.Unmarshal(actual, &actualValue); err != nil {
		return false, ErrInvalidAnswerFormat
	}

	return correctValue == actualValue, nil
}

func checkText(
	correct json.RawMessage,
	actual json.RawMessage,
) (bool, error) {
	var correctValue *string
	var actualValue *string

	if err := json.Unmarshal(correct, &correctValue); err != nil || correctValue == nil {
		return false, errInvalidCorrectAnswerFormat
	}

	if err := json.Unmarshal(actual, &actualValue); err != nil || actualValue == nil {
		return false, ErrInvalidAnswerFormat
	}

	return strings.TrimSpace(*correctValue) == strings.TrimSpace(*actualValue), nil
}

func checkCheckbox(
	correct json.RawMessage,
	actual json.RawMessage,
) (bool, error) {
	var correctValues []string
	var actualValues []string

	if err := json.Unmarshal(correct, &correctValues); err != nil {
		return false, errInvalidCorrectAnswerFormat
	}

	if err := json.Unmarshal(actual, &actualValues); err != nil {
		return false, ErrInvalidAnswerFormat
	}

	if len(correctValues) != len(actualValues) {
		return false, nil
	}

	sort.Strings(correctValues)
	sort.Strings(actualValues)

	for i := range correctValues {
		if correctValues[i] != actualValues[i] {
			return false, nil
		}
	}

	return true, nil
}
