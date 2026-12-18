package httpapi

import (
	"io"
	"net/http"

	"github.com/s7-project/mockinterview-initial/backend/internal/domain"
	"github.com/s7-project/mockinterview-initial/backend/internal/mlengine"
	"github.com/s7-project/mockinterview-initial/backend/internal/repository"
)

// GET /healthz - liveness for humans, orchestrators and CI. The ML engine is
// a dependency, not a part of this process: an unreachable engine does not
// kill the backend, it just reports "unreachable".
func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	dbStatus := "ok"
	if s.pingDB != nil {
		if err := s.pingDB(); err != nil {
			dbStatus = "unreachable"
		}
	}
	mlStatus := "ok"
	if err := s.ml.Healthz(r.Context()); err != nil {
		mlStatus = "unreachable"
	}
	status := "ok"
	if dbStatus != "ok" {
		status = "degraded"
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	writeJSON(w, http.StatusOK, healthResponse{
		Status:   status,
		Version:  Version,
		Database: dbStatus,
		MLEngine: mlStatus,
	})
}

// GET /api/v1/meta - interview configuration data for the client UI.
func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	meta, err := s.interviews.Meta(r.Context())
	if err != nil {
		if !respondServiceError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load interview metadata.")
		}
		return
	}
	writeJSON(w, http.StatusOK, metaResponseFrom(meta))
}

func metaResponseFrom(m mlengine.Meta) metaResponse {
	return metaResponse{
		Categories:            m.Categories,
		Difficulties:          m.Difficulties,
		QuestionsPerInterview: m.QuestionsPerInterview,
		STTAvailable:          m.STTAvailable,
		Evaluator:             m.Evaluator,
	}
}

// POST /api/v1/interviews - start an interview; the ML engine picks the
// questions, the backend persists them.
func (s *Server) handleCreateInterview(w http.ResponseWriter, r *http.Request) {
	var req interviewCreateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}
	if errs := req.Validate(); len(errs) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "Please fix the highlighted fields", errs...)
		return
	}
	user := UserFromRequest(r)
	iv, questions, err := s.interviews.Create(r.Context(), user.ID, req.Category, req.Difficulty)
	if err != nil {
		if !respondServiceError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start the interview. Please try again.")
		}
		return
	}
	writeJSON(w, http.StatusCreated, toState(iv, questions))
}

// GET /api/v1/interviews - history list.
func (s *Server) handleListInterviews(w http.ResponseWriter, r *http.Request) {
	user := UserFromRequest(r)
	items, err := s.interviews.List(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load your interviews.")
		return
	}
	out := make([]interviewSummary, 0, len(items))
	for _, item := range items {
		out = append(out, toSummary(item))
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/v1/stats - dashboard aggregates.
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	user := UserFromRequest(r)
	stats, err := s.interviews.Stats(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load your stats.")
		return
	}
	writeJSON(w, http.StatusOK, toStatsResponse(stats))
}

// GET /api/v1/interviews/{id} - progress + current question.
func (s *Server) handleGetInterview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	iv, questions, err := s.interviews.Get(r.Context(), UserFromRequest(r).ID, id)
	if err != nil {
		if !respondServiceError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the interview.")
		}
		return
	}
	writeJSON(w, http.StatusOK, toState(iv, questions))
}

// POST /api/v1/interviews/{id}/answers - submit the answer to the CURRENT
// question. (Breaking change from v0: no question_id in the body; the server
// always knows which question is next and enforces order.)
func (s *Server) handleSubmitText(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		AnswerText string `json:"answer_text"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}
	result, err := s.interviews.SubmitText(r.Context(), UserFromRequest(r).ID, id, req.AnswerText)
	if err != nil {
		if !respondServiceError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not submit the answer.")
		}
		return
	}
	writeJSON(w, http.StatusOK, answerResult{
		Completed: result.Completed,
		State:     toState(result.Interview, result.Questions),
	})
}

// POST /api/v1/interviews/{id}/answers/audio - submit a recording for the
// current question (multipart form, "audio" file part).
func (s *Server) handleSubmitAudio(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	contentType, data, ok := readAudioPart(w, r, s.cfg.MaxAudioBytes)
	if !ok {
		return
	}
	result, err := s.interviews.SubmitAudio(r.Context(), UserFromRequest(r).ID, id, contentType, data)
	if err != nil {
		if !respondServiceError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not submit the answer.")
		}
		return
	}
	writeJSON(w, http.StatusOK, answerResult{
		Completed:  result.Completed,
		State:      toState(result.Interview, result.Questions),
		Transcript: result.Transcript,
	})
}

// readAudioPart extracts the "audio" file part, enforcing the size cap. The
// caller (service) validates media type and emptiness so those errors keep
// their domain messages.
func readAudioPart(w http.ResponseWriter, r *http.Request, maxBytes int64) (string, []byte, bool) {
	// Enough headroom over the audio cap for the multipart wrapper.
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(64<<10))
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the recording as multipart/form-data with an 'audio' file part")
		return "", nil, false
	}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "Could not read the upload")
			return "", nil, false
		}
		if part.FormName() != "audio" {
			io.Copy(io.Discard, part) // ignore other fields
			continue
		}
		contentType := part.Header.Get("Content-Type")
		data, err := io.ReadAll(io.LimitReader(part, maxBytes+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "Could not read the recording")
			return "", nil, false
		}
		if int64(len(data)) > maxBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Recording is too large")
			return "", nil, false
		}
		return contentType, data, true
	}
	writeError(w, http.StatusUnprocessableEntity, "validation_error", "Upload an audio recording in the 'audio' field")
	return "", nil, false
}

// GET /api/v1/interviews/{id}/report - the full scored report.
func (s *Server) handleGetReport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	iv, questions, err := s.interviews.Report(r.Context(), UserFromRequest(r).ID, id)
	if err != nil {
		if !respondServiceError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the report.")
		}
		return
	}
	if len(iv.Report) == 0 { // defensive: completed interviews always have one
		writeError(w, http.StatusInternalServerError, "internal_error", "The report is missing.")
		return
	}

	answered := 0
	qs := make([]reportQuestion, 0, len(questions))
	for _, q := range questions {
		if q.Answered() {
			answered++
		}
		qs = append(qs, reportQuestion{
			ID:         q.ID,
			Order:      q.Order,
			Question:   q.Text,
			Topic:      q.Topic,
			Difficulty: q.Difficulty,
			Answer:     q.AnswerText,
			AnswerMode: q.AnswerMode,
			Score:      q.Score,
			Evaluation: q.Evaluation,
		})
	}
	writeJSON(w, http.StatusOK, reportResponse{
		ID:             iv.ID,
		Category:       iv.Category,
		Difficulty:     iv.Difficulty,
		Status:         string(iv.Status),
		OverallScore:   iv.OverallScore,
		Classification: iv.Classification,
		Answered:       answered,
		TotalQuestions: len(questions),
		CreatedAt:      timeString(iv.CreatedAt),
		CompletedAt:    timePtrString(iv.CompletedAt),
		Report:         iv.Report,
		Questions:      qs,
	})
}

// ---- mapping helpers ----

func toState(iv *domain.Interview, questions []domain.InterviewQuestion) interviewState {
	state := interviewState{
		ID:             iv.ID,
		Category:       iv.Category,
		Difficulty:     iv.Difficulty,
		Status:         string(iv.Status),
		TotalQuestions: len(questions),
	}
	for i := range questions {
		if questions[i].Answered() {
			state.Answered++
		}
	}
	if iv.Status == domain.StatusInProgress {
		for i := range questions {
			if !questions[i].Answered() {
				state.CurrentQuestion = &currentQuestion{
					ID:    questions[i].ID,
					Order: questions[i].Order,
					Text:  questions[i].Text,
				}
				break
			}
		}
	}
	return state
}

func toSummary(in repository.InterviewSummary) interviewSummary {
	iv := in.Interview
	return interviewSummary{
		ID:             iv.ID,
		Category:       iv.Category,
		Difficulty:     iv.Difficulty,
		Status:         string(iv.Status),
		OverallScore:   iv.OverallScore,
		Classification: iv.Classification,
		Answered:       in.Answered,
		TotalQuestions: in.TotalQuestions,
		CreatedAt:      timeString(iv.CreatedAt),
		CompletedAt:    timePtrString(iv.CompletedAt),
	}
}

// stats conversion happens field-by-field to keep the layers decoupled.
func toStatsResponse(in repository.Stats) statsResponse {
	return statsResponse{
		Completed:    in.Completed,
		InProgress:   in.InProgress,
		AverageScore: in.AverageScore,
		BestScore:    in.BestScore,
	}
}
