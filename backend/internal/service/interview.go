package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/s7-project/mockinterview-initial/backend/internal/domain"
	"github.com/s7-project/mockinterview-initial/backend/internal/mlengine"
	"github.com/s7-project/mockinterview-initial/backend/internal/repository"
)

// maxAnswerLength caps a typed answer, matching the client textarea.
const maxAnswerLength = 5000

// InterviewService owns the interview lifecycle: creating interviews from
// engine-picked questions, enforcing answer order, delegating evaluation and
// report building to the ML engine, and persisting results.
type InterviewService struct {
	interviews *repository.Interviews
	ml         *mlengine.Client
	uploadsDir string
	maxAudio   int64
	logger     *slog.Logger
}

func NewInterviewService(interviews *repository.Interviews, ml *mlengine.Client, uploadsDir string, maxAudio int64, logger *slog.Logger) *InterviewService {
	return &InterviewService{
		interviews: interviews,
		ml:         ml,
		uploadsDir: uploadsDir,
		maxAudio:   maxAudio,
		logger:     logger,
	}
}

// SubmitResult is the outcome of submitting one answer.
type SubmitResult struct {
	Completed  bool
	Interview  *domain.Interview
	Questions  []domain.InterviewQuestion
	Transcript string // set for audio answers
}

// Meta proxies the engine capabilities that configure the client UI.
func (s *InterviewService) Meta(ctx context.Context) (mlengine.Meta, error) {
	meta, err := s.ml.Meta(ctx)
	if err != nil {
		return meta, s.wrapMLError(err, "Could not load interview metadata. Is the ML engine running?")
	}
	return meta, nil
}

// Create starts a new interview with engine-selected questions.
func (s *InterviewService) Create(ctx context.Context, userID int64, category, difficulty string) (*domain.Interview, []domain.InterviewQuestion, error) {
	picked, err := s.ml.SelectQuestions(ctx, category, difficulty, 5)
	if err != nil {
		var apiErr *mlengine.APIError
		if errors.As(err, &apiErr) && apiErr.Status == 422 {
			return nil, nil, newErr(KindValidation, "Unknown category or difficulty")
		}
		return nil, nil, s.wrapMLError(err, "Could not prepare questions. Please try again in a moment.")
	}
	if len(picked) == 0 {
		return nil, nil, s.wrapMLError(fmt.Errorf("engine returned zero questions"), "Could not prepare questions. Please try again in a moment.")
	}

	iv := domain.Interview{UserID: userID, Category: category, Difficulty: difficulty}
	questions := make([]domain.InterviewQuestion, len(picked))
	for i, p := range picked {
		questions[i] = domain.InterviewQuestion{
			Order:      p.Order,
			Text:       p.Text,
			Topic:      p.Topic,
			Difficulty: p.Difficulty,
			Concepts:   p.Concepts,
		}
	}
	iv, qs, err := s.interviews.CreateWithQuestions(ctx, iv, questions)
	if err != nil {
		return nil, nil, err
	}
	return &iv, qs, nil
}

// Get returns an owned interview with its questions.
func (s *InterviewService) Get(ctx context.Context, userID, interviewID int64) (*domain.Interview, []domain.InterviewQuestion, error) {
	iv, questions, err := s.loadOwned(ctx, userID, interviewID)
	if err != nil {
		return nil, nil, err
	}
	return iv, questions, nil
}

// List returns the user's interviews with answer counts, newest first.
func (s *InterviewService) List(ctx context.Context, userID int64) ([]repository.InterviewSummary, error) {
	return s.interviews.ListByUser(ctx, userID)
}

// Stats returns the user's dashboard aggregates.
func (s *InterviewService) Stats(ctx context.Context, userID int64) (repository.Stats, error) {
	return s.interviews.StatsByUser(ctx, userID)
}

// SubmitText answers the current question with typed text.
func (s *InterviewService) SubmitText(ctx context.Context, userID, interviewID int64, answer string) (SubmitResult, error) {
	iv, questions, err := s.loadOwned(ctx, userID, interviewID)
	if err != nil {
		return SubmitResult{}, err
	}
	current, err := s.currentQuestion(iv, questions)
	if err != nil {
		return SubmitResult{}, err
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return SubmitResult{}, newErr(KindValidation, "Answer cannot be empty")
	}
	if len(answer) > maxAnswerLength {
		return SubmitResult{}, newErr(KindValidation, "Answer is too long (max 5000 characters)")
	}
	return s.evaluateAndSave(ctx, iv, questions, current, answer, "text", nil)
}

// SubmitAudio answers the current question with a recording. The audio is
// transcribed by the ML engine first; nothing is scored or stored unless a
// transcript comes back.
func (s *InterviewService) SubmitAudio(ctx context.Context, userID, interviewID int64, contentType string, data []byte) (SubmitResult, error) {
	if !strings.HasPrefix(contentType, "audio/") && contentType != "video/webm" {
		return SubmitResult{}, newErr(KindUnsupportedMedia, "Upload an audio recording")
	}
	if len(data) == 0 {
		return SubmitResult{}, newErr(KindValidation, "The recording is empty")
	}
	if int64(len(data)) > s.maxAudio {
		return SubmitResult{}, newErr(KindPayloadTooLarge, "Recording is too large")
	}

	iv, questions, err := s.loadOwned(ctx, userID, interviewID)
	if err != nil {
		return SubmitResult{}, err
	}
	current, err := s.currentQuestion(iv, questions)
	if err != nil {
		return SubmitResult{}, err
	}

	meta, err := s.ml.Meta(ctx)
	if err != nil {
		return SubmitResult{}, s.wrapMLError(err, "Could not reach the ML engine. Please try again or type your answer.")
	}
	if !meta.STTAvailable {
		return SubmitResult{}, newErr(KindNotImplemented,
			"Speech-to-text is not enabled on this server, so audio answers cannot be evaluated. Please type your answer instead.")
	}

	audioPath, err := s.storeRecording(iv.ID, current.ID, data)
	if err != nil {
		return SubmitResult{}, err
	}

	transcript, err := s.ml.Transcribe(ctx, data, contentType)
	if err != nil {
		os.Remove(audioPath)
		var apiErr *mlengine.APIError
		if errors.As(err, &apiErr) && apiErr.Status == 422 {
			return SubmitResult{}, newErr(KindValidation, "No speech was detected. Please re-record or type your answer.")
		}
		return SubmitResult{}, s.wrapMLError(err, "Could not transcribe the recording. Please try again or type your answer.")
	}
	transcript = strings.TrimSpace(transcript)
	if transcript == "" {
		os.Remove(audioPath)
		return SubmitResult{}, newErr(KindValidation, "No speech was detected. Please re-record or type your answer.")
	}

	result, err := s.evaluateAndSave(ctx, iv, questions, current, transcript, "audio", &audioPath)
	if err != nil {
		if !result.Completed { // best effort: drop the orphaned recording on failure
			os.Remove(audioPath)
		}
		return SubmitResult{}, err
	}
	result.Transcript = transcript
	return result, nil
}

// Report returns a completed interview with its questions and full report.
func (s *InterviewService) Report(ctx context.Context, userID, interviewID int64) (*domain.Interview, []domain.InterviewQuestion, error) {
	iv, questions, err := s.loadOwned(ctx, userID, interviewID)
	if err != nil {
		return nil, nil, err
	}
	if iv.Status != domain.StatusCompleted {
		return nil, nil, newErr(KindConflict, "Interview is not completed yet")
	}
	return iv, questions, nil
}

// loadOwned fetches the interview + questions, or maps ownership/absence to 404.
func (s *InterviewService) loadOwned(ctx context.Context, userID, interviewID int64) (*domain.Interview, []domain.InterviewQuestion, error) {
	iv, err := s.interviews.GetForUser(ctx, interviewID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil, newErr(KindNotFound, "Interview not found")
		}
		return nil, nil, err
	}
	questions, err := s.interviews.Questions(ctx, interviewID)
	if err != nil {
		return nil, nil, err
	}
	return iv, questions, nil
}

// currentQuestion enforces the interview rules: in progress, unanswered
// questions remain, and answers always apply to the next unanswered question.
func (s *InterviewService) currentQuestion(iv *domain.Interview, questions []domain.InterviewQuestion) (*domain.InterviewQuestion, error) {
	if iv.Status != domain.StatusInProgress {
		return nil, newErr(KindConflict, "This interview is already completed")
	}
	for i := range questions {
		if !questions[i].Answered() {
			return &questions[i], nil
		}
	}
	return nil, newErr(KindConflict, "This interview is already completed")
}

// evaluateAndSave scores one answer through the ML engine, finalises the
// interview when the last question is answered, and persists everything.
func (s *InterviewService) evaluateAndSave(ctx context.Context, iv *domain.Interview, questions []domain.InterviewQuestion,
	current *domain.InterviewQuestion, answerText, mode string, audioPath *string) (SubmitResult, error) {

	evaluation, err := s.ml.Evaluate(ctx, mlengine.EvaluateRequest{
		Question:   current.Text,
		Concepts:   current.Concepts,
		Difficulty: current.Difficulty,
		Topic:      current.Topic,
		Answer:     answerText,
	})
	if err != nil {
		return SubmitResult{}, s.wrapMLError(err, "Could not evaluate the answer. Please try again.")
	}

	now := time.Now().UTC()
	current.AnswerText = &answerText
	current.AnswerMode = &mode
	current.AudioPath = audioPath
	current.Score = &evaluation.Score
	if current.Evaluation, err = json.Marshal(evaluation); err != nil {
		return SubmitResult{}, err
	}
	current.AnsweredAt = &now

	completed := true
	for i := range questions {
		if !questions[i].Answered() {
			completed = false
			break
		}
	}

	if completed {
		report, err := s.buildReport(ctx, iv, questions, evaluation.Evaluator)
		if err != nil {
			return SubmitResult{}, err
		}
		iv.Report, err = json.Marshal(report)
		if err != nil {
			return SubmitResult{}, err
		}
		iv.OverallScore = &report.OverallScore
		iv.Classification = &report.Classification
		iv.Status = domain.StatusCompleted
		completedAt := now
		iv.CompletedAt = &completedAt
	}

	if err := s.interviews.SaveAnswer(ctx, iv, current, completed); err != nil {
		return SubmitResult{}, err
	}
	return SubmitResult{Completed: completed, Interview: iv, Questions: questions}, nil
}

// buildReport asks the ML engine for the final report from answered questions.
func (s *InterviewService) buildReport(ctx context.Context, iv *domain.Interview, questions []domain.InterviewQuestion, evaluator string) (mlengine.Report, error) {
	items := make([]mlengine.ReportItem, 0, len(questions))
	for _, q := range questions {
		var evaluation mlengine.Evaluation
		if err := json.Unmarshal(q.Evaluation, &evaluation); err != nil {
			return mlengine.Report{}, fmt.Errorf("decode evaluation of question %d: %w", q.ID, err)
		}
		items = append(items, mlengine.ReportItem{
			Topic:           q.Topic,
			Score:           evaluation.Score,
			Breakdown:       evaluation.Breakdown,
			MissingConcepts: evaluation.MissingConcepts,
			Verdict:         evaluation.Verdict,
		})
	}
	report, err := s.ml.BuildReport(ctx, mlengine.ReportRequest{
		Category:   iv.Category,
		Difficulty: iv.Difficulty,
		Evaluator:  evaluator,
		Items:      items,
	})
	if err != nil {
		return mlengine.Report{}, s.wrapMLError(err, "Could not build the final report. Please try again.")
	}
	return report, nil
}

// storeRecording writes the audio under the uploads dir with a server-generated
// name (the original filename is never trusted).
func (s *InterviewService) storeRecording(interviewID, questionID int64, data []byte) (string, error) {
	if err := os.MkdirAll(s.uploadsDir, 0o755); err != nil {
		return "", fmt.Errorf("create uploads dir: %w", err)
	}
	path := filepath.Join(s.uploadsDir, fmt.Sprintf("interview%d_q%d.webm", interviewID, questionID))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("store recording: %w", err)
	}
	return path, nil
}

// wrapMLError turns ML engine failures into a service error; transport
// failures ("unreachable") are logged with the cause, engine-side errors with
// the response snippet, so operators can tell them apart.
func (s *InterviewService) wrapMLError(err error, message string) *Error {
	if apiErr, ok := errors.AsType[*mlengine.APIError](err); ok {
		s.logger.Error("ml engine call failed", "status", apiErr.Status, "method", apiErr.Method,
			"path", apiErr.Path, "body", apiErr.Body)
		return newErr(KindMLEngine, message)
	}
	s.logger.Error("ml engine unreachable", "url", s.ml.BaseURL(), "error", err)
	return newErr(KindMLEngine, message)
}
