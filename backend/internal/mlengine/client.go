// Package mlengine is the typed HTTP client for the ML engine service
// (ml_engine/, a standalone FastAPI app). It is the single seam between the
// two codebases: everything that crosses it is a documented JSON contract
// (see api/ml-engine.openapi.yaml).
package mlengine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

// APIError is a non-2xx response from the ML engine. Transport failures
// (engine down, timeouts) surface as ordinary errors instead, letting callers
// tell "the engine answered badly" from "the engine is unreachable".
type APIError struct {
	Status int
	Method string
	Path   string
	Body   string
}

func (e *APIError) Error() string {
	snippet := e.Body
	if len(snippet) > 200 {
		snippet = snippet[:200] + "..."
	}
	return fmt.Sprintf("ml engine: %s %s: status %d: %s", e.Method, e.Path, e.Status, snippet)
}

// Meta mirrors GET /v1/meta.
type Meta struct {
	Categories            []string `json:"categories"`
	Difficulties          []string `json:"difficulties"`
	QuestionsPerInterview int      `json:"questions_per_interview"`
	STTAvailable          bool     `json:"stt_available"`
	Evaluator             string   `json:"evaluator"`
}

// Question is one picked interview question, including the reference concepts
// that must be persisted (and never shown mid-interview).
type Question struct {
	Order      int      `json:"order"`
	Text       string   `json:"text"`
	Topic      string   `json:"topic"`
	Difficulty string   `json:"difficulty"`
	Concepts   []string `json:"concepts"`
}

// EvaluateRequest mirrors POST /v1/evaluate.
type EvaluateRequest struct {
	Question   string   `json:"question"`
	Concepts   []string `json:"concepts"`
	Difficulty string   `json:"difficulty"`
	Topic      string   `json:"topic"`
	Answer     string   `json:"answer"`
}

// Evaluation is the scored result for one answer.
type Evaluation struct {
	Score           int            `json:"score"`
	Verdict         string         `json:"verdict"`
	Breakdown       map[string]int `json:"breakdown"`
	MatchedConcepts []string       `json:"matched_concepts"`
	MissingConcepts []string       `json:"missing_concepts"`
	Feedback        string         `json:"feedback"`
	Evaluator       string         `json:"evaluator"`
}

// ReportItem is one answered question's contribution to the final report.
type ReportItem struct {
	Topic           string         `json:"topic"`
	Score           int            `json:"score"`
	Breakdown       map[string]int `json:"breakdown"`
	MissingConcepts []string       `json:"missing_concepts"`
	Verdict         string         `json:"verdict"`
}

// ReportRequest mirrors POST /v1/report.
type ReportRequest struct {
	Category   string       `json:"category"`
	Difficulty string       `json:"difficulty"`
	Evaluator  string       `json:"evaluator"`
	Items      []ReportItem `json:"items"`
}

// Report is the final interview report.
type Report struct {
	OverallScore         int              `json:"overall_score"`
	Classification       string           `json:"classification"`
	DimensionAverages    map[string]int   `json:"dimension_averages"`
	Strengths            []string         `json:"strengths"`
	Weaknesses           []string         `json:"weaknesses"`
	MissingConcepts      []MissingConcept `json:"missing_concepts"`
	Suggestions          []string         `json:"suggestions"`
	RecommendedTopics    []string         `json:"recommended_topics"`
	PersonalisedFeedback string           `json:"personalised_feedback"`
	Evaluator            string           `json:"evaluator"`
}

// MissingConcept is a concept the user should study, with its topic.
type MissingConcept struct {
	Concept string `json:"concept"`
	Topic   string `json:"topic"`
}

// Client talks to the ML engine. Safe for concurrent use.
type Client struct {
	base string
	http *http.Client
}

// New builds a client for the engine at baseURL with the given per-request timeout.
func New(baseURL string, timeout time.Duration) *Client {
	return &Client{
		base: strings.TrimRight(baseURL, "/"),
		http: &http.Client{Timeout: timeout},
	}
}

// BaseURL reports the configured engine address (used in logs and errors).
func (c *Client) BaseURL() string { return c.base }

// Healthz checks the engine's liveness endpoint with a short timeout.
func (c *Client) Healthz(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode/100 != 2 {
		return &APIError{Status: resp.StatusCode, Method: http.MethodGet, Path: "/healthz"}
	}
	return nil
}

// Meta fetches engine capabilities.
func (c *Client) Meta(ctx context.Context) (Meta, error) {
	var meta Meta
	err := c.getJSON(ctx, "/v1/meta", &meta)
	return meta, err
}

// SelectQuestions asks the engine to pick questions for a new interview.
func (c *Client) SelectQuestions(ctx context.Context, category, difficulty string, n int) ([]Question, error) {
	body := map[string]any{"category": category, "difficulty": difficulty, "n": n}
	var out struct {
		Questions []Question `json:"questions"`
	}
	if err := c.postJSON(ctx, "/v1/questions/select", body, &out); err != nil {
		return nil, err
	}
	return out.Questions, nil
}

// Evaluate scores one answer.
func (c *Client) Evaluate(ctx context.Context, req EvaluateRequest) (Evaluation, error) {
	var out Evaluation
	err := c.postJSON(ctx, "/v1/evaluate", req, &out)
	return out, err
}

// BuildReport builds the final report from answered questions.
func (c *Client) BuildReport(ctx context.Context, req ReportRequest) (Report, error) {
	var out Report
	err := c.postJSON(ctx, "/v1/report", req, &out)
	return out, err
}

// Transcribe sends an audio recording and returns its transcript. The
// recording's content type is set on the multipart part itself so the engine's
// own media-type check still applies (defence in depth).
func (c *Client) Transcribe(ctx context.Context, audio []byte, contentType string) (string, error) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="audio"; filename="answer.webm"`)},
		"Content-Type":        {contentType},
	})
	if err != nil {
		return "", err
	}
	if _, err := part.Write(audio); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}

	var out struct {
		Transcript string `json:"transcript"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/transcribe", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if err := c.do(req, &out); err != nil {
		return "", err
	}
	return out.Transcript, nil
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, out)
}

func (c *Client) postJSON(ctx context.Context, path string, body, out any) error {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, out)
}

func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err // transport failure: engine unreachable or timed out
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return &APIError{Status: resp.StatusCode, Method: req.Method, Path: req.URL.Path, Body: string(body)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("ml engine: decode %s response: %w", req.URL.Path, err)
	}
	return nil
}
