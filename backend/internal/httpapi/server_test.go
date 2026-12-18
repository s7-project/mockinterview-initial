package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/s7-project/mockinterview-initial/backend/internal/auth"
	"github.com/s7-project/mockinterview-initial/backend/internal/config"
	"github.com/s7-project/mockinterview-initial/backend/internal/database"
	"github.com/s7-project/mockinterview-initial/backend/internal/mlengine"
	"github.com/s7-project/mockinterview-initial/backend/internal/repository"
	"github.com/s7-project/mockinterview-initial/backend/internal/service"
)

// ---- test ML engine stub ----

// stubML implements just enough of the ML engine contract for the API tests:
// two categories ("Go", "SQL"), five questions, fixed-score evaluation.
type stubML struct {
	mu          sync.Mutex
	sttAvail    bool
	transcripts int // times /v1/transcribe was called
	evaluations int
	reports     int
}

func (s *stubML) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/healthz":
		writeStub(w, http.StatusOK, map[string]any{"status": "ok", "evaluator": "keyword", "stt_available": s.sttAvail})
	case r.Method == http.MethodGet && r.URL.Path == "/v1/meta":
		writeStub(w, http.StatusOK, map[string]any{
			"categories": []string{"Go", "SQL"}, "difficulties": []string{"easy", "medium", "hard"},
			"questions_per_interview": 5, "stt_available": s.sttAvail, "evaluator": "keyword",
		})
	case r.Method == http.MethodPost && r.URL.Path == "/v1/questions/select":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["category"] != "Go" && body["category"] != "SQL" {
			writeStub(w, http.StatusUnprocessableEntity, map[string]any{"detail": "Unknown category or difficulty"})
			return
		}
		questions := make([]map[string]any, 5)
		for i := range questions {
			questions[i] = map[string]any{
				"order": i + 1, "text": fmt.Sprintf("Stub question %d?", i+1),
				"topic": fmt.Sprintf("Topic %d", i+1), "difficulty": "easy",
				"concepts": []string{"alpha", "beta", "gamma"},
			}
		}
		writeStub(w, http.StatusOK, map[string]any{"questions": questions})
	case r.Method == http.MethodPost && r.URL.Path == "/v1/evaluate":
		s.mu.Lock()
		s.evaluations++
		s.mu.Unlock()
		writeStub(w, http.StatusOK, map[string]any{
			"score": 75, "verdict": "Partially correct",
			"breakdown":        map[string]int{"relevance": 80, "keywords": 70, "correctness": 70, "completeness": 60, "clarity": 80},
			"matched_concepts": []string{"alpha"}, "missing_concepts": []string{"beta", "gamma"},
			"feedback": "Covered alpha.", "evaluator": "keyword",
		})
	case r.Method == http.MethodPost && r.URL.Path == "/v1/report":
		s.mu.Lock()
		s.reports++
		s.mu.Unlock()
		writeStub(w, http.StatusOK, map[string]any{
			"overall_score": 75, "classification": "Good",
			"dimension_averages":    map[string]int{"relevance": 80, "keywords": 70, "correctness": 70, "completeness": 60, "clarity": 80},
			"strengths":             []string{"Solid understanding of Topic 1 (75/100)"},
			"weaknesses":            []string{"Topic 2 needs work (75/100)"},
			"missing_concepts":      []map[string]string{{"concept": "beta", "topic": "Topic 2"}},
			"suggestions":           []string{"Revise the key terms for each topic."},
			"recommended_topics":    []string{"Go: Topic 1"},
			"personalised_feedback": "You scored 75/100 in this easy Go interview (Good).",
			"evaluator":             "keyword",
		})
	case r.Method == http.MethodPost && r.URL.Path == "/v1/transcribe":
		s.mu.Lock()
		s.transcripts++
		s.mu.Unlock()
		if !s.sttAvail {
			writeStub(w, http.StatusNotImplemented, map[string]any{"detail": "No speech-to-text engine is installed on the ML engine."})
			return
		}
		writeStub(w, http.StatusOK, map[string]any{"transcript": "A stub transcript of the recording."})
	default:
		writeStub(w, http.StatusNotFound, map[string]any{"detail": "not found"})
	}
}

func (s *stubML) counts() (evaluations, reports, transcripts int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.evaluations, s.reports, s.transcripts
}

func writeStub(w http.ResponseWriter, status int, body any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// ---- test environment ----

type testEnv struct {
	t          *testing.T
	handler    http.Handler
	uploadsDir string
	ml         *stubML
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWithML(t, &stubML{})
}

func newTestEnvWithML(t *testing.T, ml *stubML) *testEnv {
	t.Helper()
	mlSrv := httptest.NewServer(http.HandlerFunc(ml.handle))
	t.Cleanup(mlSrv.Close)

	dir := t.TempDir()
	db, err := database.Open(context.Background(), "sqlite://"+filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	require.NoError(t, database.Migrate(db, "sqlite"))
	t.Cleanup(func() { db.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		Addr:           ":0",
		DatabaseURL:    "sqlite://" + filepath.Join(dir, "test.db"),
		JWTSecret:      []byte("test-secret-key-please-ignore"),
		AccessTokenTTL: time.Hour,
		CORSOrigins:    []string{"http://localhost:5173"},
		MLEngineURL:    mlSrv.URL,
		MLTimeout:      5 * time.Second,
		UploadDir:      filepath.Join(dir, "uploads"),
		MaxAudioBytes:  10 << 20,
	}

	users := repository.NewUsers(db)
	interviews := repository.NewInterviews(db)
	mlClient := mlengine.New(cfg.MLEngineURL, cfg.MLTimeout)
	tokens := auth.NewTokens(cfg.JWTSecret, cfg.AccessTokenTTL)

	handler := NewServer(Deps{
		Config:      cfg,
		Tokens:      tokens,
		AuthService: service.NewAuthService(users, tokens),
		Interviews:  service.NewInterviewService(interviews, mlClient, cfg.UploadDir, cfg.MaxAudioBytes, logger),
		ML:          mlClient,
		Logger:      logger,
		PingDB:      func() error { return db.PingContext(context.Background()) },
	})
	return &testEnv{t: t, handler: handler, uploadsDir: cfg.UploadDir, ml: ml}
}

// ---- tiny JSON test client ----

type response struct {
	status  int
	headers http.Header
	body    []byte
}

func (e *testEnv) do(method, path string, body any, token string, contentType string) response {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		switch v := body.(type) {
		case *bytes.Buffer:
			rd = v
		case []byte:
			rd = bytes.NewReader(v)
		case string:
			rd = strings.NewReader(v)
		default:
			b, err := json.Marshal(body)
			require.NoError(e.t, err)
			rd = bytes.NewReader(b)
		}
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil && contentType == "" {
		contentType = "application/json"
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return response{status: rec.Code, headers: rec.Header(), body: rec.Body.Bytes()}
}

func (e *testEnv) getJSON(path, token string) (response, map[string]any) {
	e.t.Helper()
	res := e.do(http.MethodGet, path, nil, token, "")
	var m map[string]any
	if len(res.body) > 0 {
		require.NoError(e.t, json.Unmarshal(res.body, &m), "body: %s", res.body)
	}
	return res, m
}

func (e *testEnv) postJSON(method, path string, body any, token string) (response, map[string]any) {
	e.t.Helper()
	res := e.do(method, path, body, token, "")
	var m map[string]any
	if len(res.body) > 0 {
		require.NoError(e.t, json.Unmarshal(res.body, &m), "body: %s", res.body)
	}
	return res, m
}

func (e *testEnv) multipart(path, token string, contentType string, data []byte) (response, map[string]any) {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if contentType != "" {
		part, err := mw.CreatePart(map[string][]string{
			"Content-Disposition": {fmt.Sprintf(`form-data; name="audio"; filename="a.webm"`)},
			"Content-Type":        {contentType},
		})
		require.NoError(e.t, err)
		_, err = part.Write(data)
		require.NoError(e.t, err)
	} else {
		var err error
		if data != nil {
			_, err = mw.CreateFormFile("audio", "a.webm")
		} else {
			_, err = mw.CreateFormField("not_audio")
		}
		require.NoError(e.t, err)
	}
	require.NoError(e.t, mw.Close())

	res := e.do(http.MethodPost, path, &buf, token, mw.FormDataContentType())
	var m map[string]any
	if len(res.body) > 0 {
		require.NoError(e.t, json.Unmarshal(res.body, &m), "body: %s", res.body)
	}
	return res, m
}

// register creates an account and returns its bearer token.
func (e *testEnv) register(email string) string {
	e.t.Helper()
	res, body := e.postJSON(http.MethodPost, "/api/v1/auth/register", map[string]string{
		"full_name": "Asha Rao", "email": email, "password": "secret123",
	}, "")
	require.Equal(e.t, http.StatusCreated, res.status, "register failed: %s", res.body)
	token, ok := body["access_token"].(string)
	require.True(e.t, ok, "no token in %v", body)
	return token
}

func errCode(t *testing.T, res response) string {
	t.Helper()
	var env struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Details []struct {
				Field   string `json:"field"`
				Message string `json:"message"`
			} `json:"details"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(res.body, &env), "body: %s", res.body)
	return env.Error.Code
}

func errDetails(t *testing.T, res response) map[string]string {
	t.Helper()
	var env struct {
		Error struct {
			Details []struct {
				Field   string `json:"field"`
				Message string `json:"message"`
			} `json:"details"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(res.body, &env))
	out := map[string]string{}
	for _, d := range env.Error.Details {
		out[d.Field] = d.Message
	}
	return out
}

// ---- tests ----

func TestHealthz(t *testing.T) {
	env := newTestEnv(t)
	res, body := env.getJSON("/healthz", "")
	require.Equal(t, http.StatusOK, res.status)
	assert.Equal(t, "ok", body["status"])
	assert.Equal(t, "ok", body["database"])
	assert.Equal(t, "ok", body["ml_engine"])
	assert.NotEmpty(t, body["version"])
}

func TestAuthFlowAndValidation(t *testing.T) {
	env := newTestEnv(t)
	token := env.register("a@b.com")

	// duplicate email -> 409 in the shared error envelope
	res, _ := env.postJSON(http.MethodPost, "/api/v1/auth/register", map[string]string{
		"full_name": "X Y", "email": "a@b.com", "password": "secret123"}, "")
	require.Equal(t, http.StatusConflict, res.status)
	assert.Equal(t, "conflict", errCode(t, res))

	// invalid email -> 422 with field details
	res, _ = env.postJSON(http.MethodPost, "/api/v1/auth/register", map[string]string{
		"full_name": "X Y", "email": "bad", "password": "secret123"}, "")
	require.Equal(t, http.StatusUnprocessableEntity, res.status)
	assert.Equal(t, "validation_error", errCode(t, res))
	assert.Contains(t, errDetails(t, res), "email")

	// weak password -> 422 with a password detail
	res, _ = env.postJSON(http.MethodPost, "/api/v1/auth/register", map[string]string{
		"full_name": "X Y", "email": "c@d.com", "password": "short"}, "")
	require.Equal(t, http.StatusUnprocessableEntity, res.status)
	assert.Contains(t, errDetails(t, res), "password")

	// wrong credentials
	res, _ = env.postJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "a@b.com", "password": "wrong"}, "")
	require.Equal(t, http.StatusUnauthorized, res.status)
	assert.Equal(t, "unauthorized", errCode(t, res))

	// login is case-insensitive on the email
	res, body := env.postJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "A@B.com", "password": "secret123"}, "")
	require.Equal(t, http.StatusOK, res.status)
	assert.Equal(t, "bearer", body["token_type"])
	assert.Equal(t, "Asha Rao", body["user"].(map[string]any)["full_name"])

	// /me round trip, and protected routes reject anonymous access
	res, body = env.getJSON("/api/v1/auth/me", token)
	require.Equal(t, http.StatusOK, res.status)
	assert.Equal(t, "a@b.com", body["email"])

	res, _ = env.getJSON("/api/v1/auth/me", "")
	require.Equal(t, http.StatusUnauthorized, res.status)
	res, _ = env.getJSON("/api/v1/interviews", "")
	require.Equal(t, http.StatusUnauthorized, res.status)
}

func TestFullInterviewTextFlow(t *testing.T) {
	env := newTestEnv(t)
	token := env.register("flow@x.com")

	res, meta := env.getJSON("/api/v1/meta", token)
	require.Equal(t, http.StatusOK, res.status)
	assert.Contains(t, meta["categories"], "Go")
	assert.EqualValues(t, 5, meta["questions_per_interview"])

	// unknown category is rejected (the engine picks the categories)
	res, _ = env.postJSON(http.MethodPost, "/api/v1/interviews", map[string]string{"category": "Rust", "difficulty": "easy"}, token)
	require.Equal(t, http.StatusUnprocessableEntity, res.status)
	assert.Equal(t, "validation_error", errCode(t, res))

	res, st := env.postJSON(http.MethodPost, "/api/v1/interviews", map[string]string{"category": "Go", "difficulty": "easy"}, token)
	require.Equal(t, http.StatusCreated, res.status)
	require.EqualValues(t, 5, st["total_questions"])
	require.EqualValues(t, 0, st["answered"])
	require.Equal(t, "in_progress", st["status"])
	assert.NotContains(t, string(res.body), "concepts") // never leak reference concepts
	iid := fmt.Sprintf("%v", st["id"])
	current, ok := st["current_question"].(map[string]any)
	require.True(t, ok)
	assert.EqualValues(t, 1, current["order"])

	// whitespace-only answers are rejected
	res, _ = env.postJSON(http.MethodPost, "/api/v1/interviews/"+iid+"/answers", map[string]string{"answer_text": "   "}, token)
	require.Equal(t, http.StatusUnprocessableEntity, res.status)
	assert.Equal(t, "validation_error", errCode(t, res))

	// answer all five questions
	var last map[string]any
	for i := 1; i <= 5; i++ {
		res, last = env.postJSON(http.MethodPost, "/api/v1/interviews/"+iid+"/answers",
			map[string]string{"answer_text": "A good answer about alpha, beta and gamma."}, token)
		require.Equal(t, http.StatusOK, res.status, "answer %d failed: %s", i, res.body)
		state := last["state"].(map[string]any)
		assert.EqualValues(t, i, state["answered"])
		if i < 5 {
			assert.Equal(t, false, last["completed"])
		}
	}
	require.Equal(t, true, last["completed"])

	// the interview is done: no current question, extra answers rejected
	res, state := env.getJSON("/api/v1/interviews/"+iid, token)
	require.Equal(t, http.StatusOK, res.status)
	assert.Nil(t, state["current_question"])
	res, _ = env.postJSON(http.MethodPost, "/api/v1/interviews/"+iid+"/answers", map[string]string{"answer_text": "again"}, token)
	require.Equal(t, http.StatusConflict, res.status)
	assert.Equal(t, "conflict", errCode(t, res))

	// report
	res, rep := env.getJSON("/api/v1/interviews/"+iid+"/report", token)
	require.Equal(t, http.StatusOK, res.status)
	assert.EqualValues(t, 75, rep["overall_score"])
	assert.Equal(t, "Good", rep["classification"])
	questions := rep["questions"].([]any)
	require.Len(t, questions, 5)
	first := questions[0].(map[string]any)
	assert.Equal(t, "Stub question 1?", first["question"])
	evaluation := first["evaluation"].(map[string]any)
	assert.Equal(t, "keyword", evaluation["evaluator"])
	assert.EqualValues(t, 75, first["score"])
	reportBody := rep["report"].(map[string]any)
	assert.Equal(t, "Good", reportBody["classification"])

	// stats and history
	res, stats := env.getJSON("/api/v1/stats", token)
	require.Equal(t, http.StatusOK, res.status)
	assert.EqualValues(t, 1, stats["completed"])
	assert.EqualValues(t, 0, stats["in_progress"])
	assert.EqualValues(t, 75, stats["average_score"])
	assert.EqualValues(t, 75, stats["best_score"])

	res = env.do(http.MethodGet, "/api/v1/interviews", nil, token, "")
	require.Equal(t, http.StatusOK, res.status)
	var hist []map[string]any
	require.NoError(t, json.Unmarshal(res.body, &hist))
	require.Len(t, hist, 1)
	row := hist[0]
	assert.Equal(t, "Go", row["category"])
	assert.EqualValues(t, 75, row["overall_score"])
	assert.EqualValues(t, 5, row["total_questions"])
	assert.EqualValues(t, 5, row["answered"])

	// every answer went through the engine exactly once
	evaluations, reports, _ := env.ml.counts()
	assert.Equal(t, 5, evaluations)
	assert.Equal(t, 1, reports)
}

func TestInterviewsArePrivateAndReportNeedsCompletion(t *testing.T) {
	env := newTestEnv(t)
	t1, t2 := env.register("p1@x.com"), env.register("p2@x.com")

	res, st := env.postJSON(http.MethodPost, "/api/v1/interviews", map[string]string{"category": "SQL", "difficulty": "hard"}, t1)
	require.Equal(t, http.StatusCreated, res.status)
	iid := fmt.Sprintf("%v", st["id"])

	// another user cannot see it, list it, or report it
	res, _ = env.getJSON("/api/v1/interviews/"+iid, t2)
	require.Equal(t, http.StatusNotFound, res.status)
	assert.Equal(t, "not_found", errCode(t, res))
	res, _ = env.getJSON("/api/v1/interviews/"+iid+"/report", t2)
	require.Equal(t, http.StatusNotFound, res.status)
	res = env.do(http.MethodGet, "/api/v1/interviews", nil, t2, "")
	require.Equal(t, http.StatusOK, res.status)
	var hist []map[string]any
	require.NoError(t, json.Unmarshal(res.body, &hist))
	assert.Empty(t, hist)

	// report before completion
	res, _ = env.getJSON("/api/v1/interviews/"+iid+"/report", t1)
	require.Equal(t, http.StatusConflict, res.status)
	assert.Equal(t, "conflict", errCode(t, res))

	// invalid id shape
	res, _ = env.getJSON("/api/v1/interviews/not-a-number", t1)
	require.Equal(t, http.StatusBadRequest, res.status)

	// unknown route returns the JSON envelope too
	res, _ = env.getJSON("/api/v1/nope", t1)
	require.Equal(t, http.StatusNotFound, res.status)
	assert.Equal(t, "not_found", errCode(t, res))
}

func TestAudioAnswers(t *testing.T) {
	t.Run("transcribed when STT is available", func(t *testing.T) {
		env := newTestEnvWithML(t, &stubML{sttAvail: true})
		token := env.register("audio@x.com")
		res, st := env.postJSON(http.MethodPost, "/api/v1/interviews", map[string]string{"category": "Go", "difficulty": "easy"}, token)
		require.Equal(t, http.StatusCreated, res.status)
		iid := fmt.Sprintf("%v", st["id"])

		res, out := env.multipart("/api/v1/interviews/"+iid+"/answers/audio", token, "audio/webm", []byte("fake-bytes"))
		require.Equal(t, http.StatusOK, res.status, "body: %s", res.body)
		assert.Equal(t, "A stub transcript of the recording.", out["transcript"])
		state := out["state"].(map[string]any)
		assert.EqualValues(t, 1, state["answered"])

		// the recording was stored under the uploads dir with a generated name
		entries, err := os.ReadDir(env.mlUploadsDir(t))
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Contains(t, entries[0].Name(), "interview1_q1.webm")
	})

	t.Run("honest 501 when STT is unavailable", func(t *testing.T) {
		env := newTestEnv(t) // sttAvail = false
		token := env.register("audio2@x.com")
		res, st := env.postJSON(http.MethodPost, "/api/v1/interviews", map[string]string{"category": "Go", "difficulty": "easy"}, token)
		require.Equal(t, http.StatusCreated, res.status)
		iid := fmt.Sprintf("%v", st["id"])

		res, out := env.multipart("/api/v1/interviews/"+iid+"/answers/audio", token, "audio/webm", []byte("fake-bytes"))
		require.Equal(t, http.StatusNotImplemented, res.status)
		assert.Equal(t, "not_implemented", errCode(t, res))
		assert.Contains(t, out, "error") // envelope present
		// nothing was stored or scored (the dir may not even exist)
		res, state := env.getJSON("/api/v1/interviews/"+iid, token)
		require.Equal(t, http.StatusOK, res.status)
		assert.EqualValues(t, 0, state["answered"])
		if entries, err := os.ReadDir(env.mlUploadsDir(t)); err == nil {
			assert.Empty(t, entries)
		}
	})

	t.Run("rejects wrong content type and missing field", func(t *testing.T) {
		env := newTestEnvWithML(t, &stubML{sttAvail: true})
		token := env.register("audio3@x.com")
		res, st := env.postJSON(http.MethodPost, "/api/v1/interviews", map[string]string{"category": "Go", "difficulty": "easy"}, token)
		require.Equal(t, http.StatusCreated, res.status)
		iid := fmt.Sprintf("%v", st["id"])

		res, _ = env.multipart("/api/v1/interviews/"+iid+"/answers/audio", token, "text/plain", []byte("nope"))
		require.Equal(t, http.StatusUnsupportedMediaType, res.status)
		assert.Equal(t, "unsupported_media_type", errCode(t, res))

		res, _ = env.multipart("/api/v1/interviews/"+iid+"/answers/audio", token, "", nil)
		require.Equal(t, http.StatusUnprocessableEntity, res.status)
	})
}

func TestMLEngineOutage(t *testing.T) {
	env := newTestEnvWithML(t, &stubML{})
	token := env.register("down@x.com")

	// point the server at a dead engine by re-creating with a closed URL:
	// simplest way is to exercise via a handler built against a closed server.
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	url := dead.URL
	dead.Close()

	dir := t.TempDir()
	db, err := database.Open(context.Background(), "sqlite://"+filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	require.NoError(t, database.Migrate(db, "sqlite"))

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		DatabaseURL: "sqlite://" + filepath.Join(dir, "test.db"),
		JWTSecret:   []byte("test-secret-key-please-ignore"),
		CORSOrigins: []string{"http://localhost:5173"},
		MLEngineURL: url, MLTimeout: 2 * time.Second,
		UploadDir: filepath.Join(dir, "uploads"), MaxAudioBytes: 10 << 20,
	}
	users := repository.NewUsers(db)
	interviews := repository.NewInterviews(db)
	mlClient := mlengine.New(cfg.MLEngineURL, cfg.MLTimeout)
	tokens := auth.NewTokens(cfg.JWTSecret, time.Hour)
	handler := NewServer(Deps{
		Config: cfg, Tokens: tokens,
		AuthService: service.NewAuthService(users, tokens),
		Interviews:  service.NewInterviewService(interviews, mlClient, cfg.UploadDir, cfg.MaxAudioBytes, logger),
		ML:          mlClient, Logger: logger,
		PingDB: func() error { return db.PingContext(context.Background()) },
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), "ml_engine_error")

	// healthz still answers, reporting the engine as unreachable
	req = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "unreachable")
}

func TestCORSMiddleware(t *testing.T) {
	env := newTestEnv(t)

	// allowed origin is echoed
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "http://localhost:5173", rec.Header().Get("Access-Control-Allow-Origin"))

	// unknown origin gets no CORS headers
	req = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))

	// preflight is answered without hitting the router
	req = httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code)
}

// mlUploadsDir returns the uploads directory the test env was configured with.
func (e *testEnv) mlUploadsDir(t *testing.T) string {
	t.Helper()
	return e.uploadsDir
}
