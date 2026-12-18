package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/s7-project/mockinterview-initial/backend/internal/domain"
)

// Interviews owns the interviews and interview_questions tables.
type Interviews struct{ db *sql.DB }

func NewInterviews(db *sql.DB) *Interviews { return &Interviews{db: db} }

// Stats is the dashboard aggregate for one user.
type Stats struct {
	Completed    int64
	InProgress   int64
	AverageScore *int // mean of completed interview scores, rounded
	BestScore    *int
}

// CreateWithQuestions stores a new interview and its questions atomically and
// returns them with generated ids and timestamps.
func (r *Interviews) CreateWithQuestions(ctx context.Context, iv domain.Interview, questions []domain.InterviewQuestion) (domain.Interview, []domain.InterviewQuestion, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Interview{}, nil, err
	}
	defer tx.Rollback()

	createdAt := time.Now().UTC()
	err = tx.QueryRowContext(ctx, `
                INSERT INTO interviews (user_id, category, difficulty, status, created_at)
                VALUES (?, ?, ?, ?, ?)
                RETURNING id`,
		iv.UserID, iv.Category, iv.Difficulty, domain.StatusInProgress, formatTime(createdAt),
	).Scan(&iv.ID)
	if err != nil {
		return domain.Interview{}, nil, err
	}
	iv.Status = domain.StatusInProgress
	iv.CreatedAt = createdAt

	for i := range questions {
		q := &questions[i]
		q.InterviewID = iv.ID
		concepts, err := marshalJSONColumn(q.Concepts)
		if err != nil {
			return domain.Interview{}, nil, err
		}
		err = tx.QueryRowContext(ctx, `
                        INSERT INTO interview_questions
                                (interview_id, order_num, text, topic, difficulty, concepts)
                        VALUES (?, ?, ?, ?, ?, ?)
                        RETURNING id`,
			iv.ID, q.Order, q.Text, q.Topic, q.Difficulty, concepts,
		).Scan(&q.ID)
		if err != nil {
			return domain.Interview{}, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.Interview{}, nil, err
	}
	return iv, questions, nil
}

// GetForUser fetches one interview owned by userID. Someone else's interview
// is indistinguishable from a missing one (ErrNotFound).
func (r *Interviews) GetForUser(ctx context.Context, id, userID int64) (*domain.Interview, error) {
	row := r.db.QueryRowContext(ctx, `
                SELECT id, user_id, category, difficulty, status, overall_score, classification, report, created_at, completed_at
                FROM interviews WHERE id = ? AND user_id = ?`, id, userID)
	return scanInterview(row)
}

// InterviewSummary is an interview plus answer counts for history lists.
type InterviewSummary struct {
	Interview      domain.Interview
	TotalQuestions int
	Answered       int
}

// ListByUser returns the user's interviews with answer counts, newest first.
// The counts come from correlated subqueries - one query, no N+1.
func (r *Interviews) ListByUser(ctx context.Context, userID int64) ([]InterviewSummary, error) {
	rows, err := r.db.QueryContext(ctx, `
                SELECT i.id, i.user_id, i.category, i.difficulty, i.status, i.overall_score, i.classification, i.report, i.created_at, i.completed_at,
                       (SELECT COUNT(*) FROM interview_questions q WHERE q.interview_id = i.id),
                       (SELECT COUNT(*) FROM interview_questions q WHERE q.interview_id = i.id AND q.answered_at IS NOT NULL)
                FROM interviews i
                WHERE i.user_id = ?
                ORDER BY i.created_at DESC, i.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []InterviewSummary
	for rows.Next() {
		var (
			total    int
			answered int
		)
		iv, err := scanInterviewRow(rows, &total, &answered)
		if err != nil {
			return nil, err
		}
		out = append(out, InterviewSummary{Interview: iv, TotalQuestions: total, Answered: answered})
	}
	return out, rows.Err()
}

// Questions returns the questions of an interview in presentation order.
func (r *Interviews) Questions(ctx context.Context, interviewID int64) ([]domain.InterviewQuestion, error) {
	rows, err := r.db.QueryContext(ctx, `
                SELECT id, interview_id, order_num, text, topic, difficulty, concepts,
                       answer_text, answer_mode, audio_path, score, evaluation, answered_at
                FROM interview_questions WHERE interview_id = ?
                ORDER BY order_num`, interviewID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.InterviewQuestion
	for rows.Next() {
		var (
			q          domain.InterviewQuestion
			concepts   sql.NullString
			answerText sql.NullString
			answerMode sql.NullString
			audioPath  sql.NullString
			score      sql.NullInt64
			evaluation sql.NullString
			answeredAt sql.NullString
		)
		if err := rows.Scan(&q.ID, &q.InterviewID, &q.Order, &q.Text, &q.Topic, &q.Difficulty, &concepts,
			&answerText, &answerMode, &audioPath, &score, &evaluation, &answeredAt); err != nil {
			return nil, err
		}
		if err := unmarshalJSONColumn(concepts, &q.Concepts); err != nil {
			return nil, fmt.Errorf("concepts of question %d: %w", q.ID, err)
		}
		q.AnswerText = nullStringToPtr(answerText)
		q.AnswerMode = nullStringToPtr(answerMode)
		q.AudioPath = nullStringToPtr(audioPath)
		if score.Valid {
			s := int(score.Int64)
			q.Score = &s
		}
		if evaluation.Valid {
			q.Evaluation = json.RawMessage(evaluation.String)
		}
		if q.AnsweredAt, err = nullTimeToPtr(answeredAt); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// SaveAnswer persists one answered question; when completed is true the
// interview row is finalised (status, report, scores, timestamp) in the same
// transaction.
func (r *Interviews) SaveAnswer(ctx context.Context, iv *domain.Interview, q *domain.InterviewQuestion, completed bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	evaluation, err := marshalJSONColumnIfSet(q.Evaluation)
	if err != nil {
		return err
	}
	var answeredAt any
	if q.AnsweredAt != nil {
		answeredAt = formatTime(*q.AnsweredAt)
	}
	if _, err = tx.ExecContext(ctx, `
                UPDATE interview_questions
                SET answer_text = ?, answer_mode = ?, audio_path = ?, score = ?, evaluation = ?, answered_at = ?
                WHERE id = ?`,
		ptrToNullString(q.AnswerText), ptrToNullString(q.AnswerMode), ptrToNullString(q.AudioPath),
		nullableIntPtr(q.Score), evaluation, answeredAt, q.ID,
	); err != nil {
		return err
	}

	if completed {
		report, err := marshalJSONColumnIfSet(iv.Report)
		if err != nil {
			return err
		}
		var completedAt any
		if iv.CompletedAt != nil {
			completedAt = formatTime(*iv.CompletedAt)
		}
		if _, err = tx.ExecContext(ctx, `
                        UPDATE interviews
                        SET status = ?, overall_score = ?, classification = ?, report = ?, completed_at = ?
                        WHERE id = ?`,
			iv.Status, nullableIntPtr(iv.OverallScore), ptrToNullString(iv.Classification), report, completedAt, iv.ID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// StatsByUser aggregates the dashboard numbers in a single query.
func (r *Interviews) StatsByUser(ctx context.Context, userID int64) (Stats, error) {
	var (
		s    Stats
		avg  sql.NullFloat64
		best sql.NullInt64
	)
	err := r.db.QueryRowContext(ctx, `
                SELECT
                        COALESCE(SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END), 0),
                        COALESCE(SUM(CASE WHEN status = 'in_progress' THEN 1 ELSE 0 END), 0),
                        AVG(CASE WHEN status = 'completed' THEN overall_score END),
                        MAX(CASE WHEN status = 'completed' THEN overall_score END)
                FROM interviews WHERE user_id = ?`, userID,
	).Scan(&s.Completed, &s.InProgress, &avg, &best)
	if err != nil {
		return Stats{}, err
	}
	if avg.Valid {
		v := int(avg.Float64 + 0.5) // round half up, matching the old Python round()
		s.AverageScore = &v
	}
	if best.Valid {
		v := int(best.Int64)
		s.BestScore = &v
	}
	return s, nil
}

func scanInterview(row interface{ Scan(...any) error }) (*domain.Interview, error) {
	iv, err := scanInterviewRow(row, nil, nil)
	if err != nil {
		return nil, err
	}
	return &iv, nil
}

// scanInterviewRow scans an interview row; optional extra columns (answer
// counts for list queries) are scanned when provided.
func scanInterviewRow(row interface{ Scan(...any) error }, total, answered *int) (domain.Interview, error) {
	var (
		iv           domain.Interview
		overallScore sql.NullInt64
		classific    sql.NullString
		report       sql.NullString
		createdAt    string
		completedAt  sql.NullString
	)
	dst := []any{&iv.ID, &iv.UserID, &iv.Category, &iv.Difficulty, &iv.Status,
		&overallScore, &classific, &report, &createdAt, &completedAt}
	if total != nil {
		dst = append(dst, total, answered)
	}
	err := row.Scan(dst...)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Interview{}, ErrNotFound
		}
		return domain.Interview{}, err
	}
	if overallScore.Valid {
		v := int(overallScore.Int64)
		iv.OverallScore = &v
	}
	iv.Classification = nullStringToPtr(classific)
	if report.Valid && report.String != "" {
		iv.Report = json.RawMessage(report.String)
	}
	t, err := parseTime(createdAt)
	if err != nil {
		return domain.Interview{}, err
	}
	iv.CreatedAt = t
	if iv.CompletedAt, err = nullTimeToPtr(completedAt); err != nil {
		return domain.Interview{}, err
	}
	return iv, nil
}

func nullableIntPtr(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

// marshalJSONColumnIfSet marshals a json.RawMessage-style column value.
func marshalJSONColumnIfSet(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	return string(raw), nil
}
