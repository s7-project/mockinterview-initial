// Package domain defines the core entities of MockMATE.
//
// These types are pure Go: no database, HTTP or JSON tags that leak into
// storage. The repository layer maps rows to these types; the httpapi layer
// maps them to wire responses. Keeping the mappings separate is what makes the
// public API free to change without touching the schema, and vice versa.
package domain

import (
	"encoding/json"
	"time"
)

// InterviewStatus enumerates the lifecycle of an interview.
type InterviewStatus string

const (
	StatusInProgress InterviewStatus = "in_progress"
	StatusCompleted  InterviewStatus = "completed"
)

// User is a registered account.
type User struct {
	ID           int64
	FullName     string
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

// Interview is one attempt by a user: five questions, answered in order,
// finished with a scored report.
type Interview struct {
	ID             int64
	UserID         int64
	Category       string
	Difficulty     string
	Status         InterviewStatus
	OverallScore   *int            // nil until the interview is completed
	Classification *string         // nil until the interview is completed
	Report         json.RawMessage // full report JSON from the ML engine, nil before completion
	CreatedAt      time.Time
	CompletedAt    *time.Time
}

// InterviewQuestion is a single question inside an interview, together with
// the user's answer and its evaluation. Concepts are the reference keywords
// the ML engine scores against - they are never sent to the client while the
// interview is in progress.
type InterviewQuestion struct {
	ID          int64
	InterviewID int64
	Order       int
	Text        string
	Topic       string
	Difficulty  string
	Concepts    []string

	AnswerText *string
	AnswerMode *string // "text" | "audio"
	AudioPath  *string
	Score      *int
	Evaluation json.RawMessage // full evaluation JSON from the ML engine, nil before answering
	AnsweredAt *time.Time
}

// Answered reports whether this question has been answered.
func (q *InterviewQuestion) Answered() bool { return q.AnsweredAt != nil }
