package httpapi

import "net/http"

// routes registers every endpoint. Go's stdlib ServeMux (with method + path
// parameter patterns, Go 1.22+) is enough: no third-party router needed.
//
// All public endpoints are versioned under /api/v1 so future breaking changes
// can ship as /api/v2 without breaking existing clients.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)

	mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.Handle("GET /api/v1/auth/me", s.requireUser(s.handleMe))

	mux.HandleFunc("GET /api/v1/meta", s.handleMeta)

	mux.Handle("POST /api/v1/interviews", s.requireUser(s.handleCreateInterview))
	mux.Handle("GET /api/v1/interviews", s.requireUser(s.handleListInterviews))
	mux.Handle("GET /api/v1/stats", s.requireUser(s.handleStats))
	mux.Handle("GET /api/v1/interviews/{id}", s.requireUser(s.handleGetInterview))
	mux.Handle("GET /api/v1/interviews/{id}/report", s.requireUser(s.handleGetReport))
	mux.Handle("POST /api/v1/interviews/{id}/answers", s.requireUser(s.handleSubmitText))
	mux.Handle("POST /api/v1/interviews/{id}/answers/audio", s.requireUser(s.handleSubmitAudio))

	// JSON 404 for everything unmatched ( ServeMux default is plain text).
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "The requested endpoint does not exist")
	})
	return mux
}
