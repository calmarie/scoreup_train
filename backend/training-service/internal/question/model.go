package question

import "encoding/json"

type Question struct {
	ID          int             `db:"id"`
	Type        string          `db:"type"`
	Difficulty  int             `db:"difficulty"`
	Topic       string          `db:"topic"`
	Skill       *string         `db:"skill"`
	Text        string          `db:"text"`
	ImageURL    *string         `db:"image_url"`
	Options     json.RawMessage `db:"options"`
	Explanation *string         `db:"explanation"`
	Data        json.RawMessage `db:"data"`
	IsActive    bool            `db:"is_active"`
	XP          int             `db:"xp"`
}

type AnswerSpec struct {
	Type          string
	CorrectAnswer json.RawMessage
}

type QuestionFilter struct {
	Difficulties []int32
	Topics       []string
	Types        []string
}
