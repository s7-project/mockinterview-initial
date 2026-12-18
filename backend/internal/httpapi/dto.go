package httpapi

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Request/response DTOs. Wire names are the v1 contract (api/openapi.yaml);
// validation rules mirror the previous backend so existing client behaviour
// (and its tests) carry over unchanged.

var (
	emailRE    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	nameRunes  = regexp.MustCompile(`[A-Za-z]`)
	digitRunes = regexp.MustCompile(`\d`)
)

// ---- auth ----

type registerRequest struct {
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (r *registerRequest) Validate() []FieldError {
	var errs []FieldError
	r.FullName = strings.TrimSpace(r.FullName)
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.Password = strings.TrimSpace(r.Password)

	if len(r.FullName) < 2 || len(r.FullName) > 100 {
		errs = append(errs, FieldError{"full_name", "Full name must be between 2 and 100 characters"})
	}
	if len(r.Email) > 254 || !emailRE.MatchString(r.Email) {
		errs = append(errs, FieldError{"email", "Enter a valid email address"})
	}
	if len(r.Password) < 8 || len(r.Password) > 72 ||
		!nameRunes.MatchString(r.Password) || !digitRunes.MatchString(r.Password) {
		errs = append(errs, FieldError{"password", "Password must be 8-72 characters and contain at least one letter and one number"})
	}
	return errs
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (r *loginRequest) Validate() []FieldError {
	var errs []FieldError
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.Password = strings.TrimSpace(r.Password)
	if r.Email == "" {
		errs = append(errs, FieldError{"email", "Email is required"})
	}
	if r.Password == "" {
		errs = append(errs, FieldError{"password", "Password is required"})
	}
	return errs
}

type userResponse struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

type tokenResponse struct {
	AccessToken string       `json:"access_token"`
	TokenType   string       `json:"token_type"`
	User        userResponse `json:"user"`
}

// ---- interviews ----

type interviewCreateRequest struct {
	Category   string `json:"category"`
	Difficulty string `json:"difficulty"`
}

func (r *interviewCreateRequest) Validate() []FieldError {
	var errs []FieldError
	r.Category = strings.TrimSpace(r.Category)
	r.Difficulty = strings.ToLower(strings.TrimSpace(r.Difficulty))
	if r.Category == "" || len(r.Category) > 60 {
		errs = append(errs, FieldError{"category", "Choose a category"})
	}
	switch r.Difficulty {
	case "easy", "medium", "hard":
	default:
		errs = append(errs, FieldError{"difficulty", "Difficulty must be easy, medium or hard"})
	}
	return errs
}

// interviewState is what the client drives the interview UI from. Reference
// concepts are deliberately absent mid-interview.
type interviewState struct {
	ID              int64            `json:"id"`
	Category        string           `json:"category"`
	Difficulty      string           `json:"difficulty"`
	Status          string           `json:"status"`
	TotalQuestions  int              `json:"total_questions"`
	Answered        int              `json:"answered"`
	CurrentQuestion *currentQuestion `json:"current_question"`
}

type currentQuestion struct {
	ID    int64  `json:"id"`
	Order int    `json:"order"`
	Text  string `json:"text"`
}

type interviewSummary struct {
	ID             int64   `json:"id"`
	Category       string  `json:"category"`
	Difficulty     string  `json:"difficulty"`
	Status         string  `json:"status"`
	OverallScore   *int    `json:"overall_score"`
	Classification *string `json:"classification"`
	Answered       int     `json:"answered"`
	TotalQuestions int     `json:"total_questions"`
	CreatedAt      string  `json:"created_at"`
	CompletedAt    *string `json:"completed_at"`
}

type answerResult struct {
	Completed  bool           `json:"completed"`
	State      interviewState `json:"state"`
	Transcript string         `json:"transcript,omitempty"`
}

type reportQuestion struct {
	ID         int64           `json:"id"`
	Order      int             `json:"order"`
	Question   string          `json:"question"`
	Topic      string          `json:"topic"`
	Difficulty string          `json:"difficulty"`
	Answer     *string         `json:"answer"`
	AnswerMode *string         `json:"answer_mode"`
	Score      *int            `json:"score"`
	Evaluation json.RawMessage `json:"evaluation"`
}

type reportResponse struct {
	ID             int64            `json:"id"`
	Category       string           `json:"category"`
	Difficulty     string           `json:"difficulty"`
	Status         string           `json:"status"`
	OverallScore   *int             `json:"overall_score"`
	Classification *string          `json:"classification"`
	Answered       int              `json:"answered"`
	TotalQuestions int              `json:"total_questions"`
	CreatedAt      string           `json:"created_at"`
	CompletedAt    *string          `json:"completed_at"`
	Report         json.RawMessage  `json:"report"`
	Questions      []reportQuestion `json:"questions"`
}

type statsResponse struct {
	Completed    int64 `json:"completed"`
	InProgress   int64 `json:"in_progress"`
	AverageScore *int  `json:"average_score"`
	BestScore    *int  `json:"best_score"`
}

type metaResponse struct {
	Categories            []string `json:"categories"`
	Difficulties          []string `json:"difficulties"`
	QuestionsPerInterview int      `json:"questions_per_interview"`
	STTAvailable          bool     `json:"stt_available"`
	Evaluator             string   `json:"evaluator"`
}

type healthResponse struct {
	Status   string `json:"status"`
	Version  string `json:"version"`
	Database string `json:"database"`
	MLEngine string `json:"ml_engine"`
}
