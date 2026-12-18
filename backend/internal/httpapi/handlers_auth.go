package httpapi

import (
	"net/http"
	"time"

	"github.com/s7-project/mockinterview-initial/backend/internal/domain"
)

// POST /api/v1/auth/register
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}
	if errs := req.Validate(); len(errs) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "Please fix the highlighted fields", errs...)
		return
	}
	user, token, err := s.auth.Register(r.Context(), req.FullName, req.Email, req.Password)
	if err != nil {
		if !respondServiceError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not create the account. Please try again.")
		}
		return
	}
	writeJSON(w, http.StatusCreated, tokenResponse{
		AccessToken: token,
		TokenType:   "bearer",
		User:        toUserResponse(user),
	})
}

// POST /api/v1/auth/login
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}
	if errs := req.Validate(); len(errs) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "Please fix the highlighted fields", errs...)
		return
	}
	user, token, err := s.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if !respondServiceError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign in. Please try again.")
		}
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{
		AccessToken: token,
		TokenType:   "bearer",
		User:        toUserResponse(user),
	})
}

// GET /api/v1/auth/me
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, toUserResponse(*UserFromRequest(r)))
}

func toUserResponse(u domain.User) userResponse {
	return userResponse{ID: u.ID, FullName: u.FullName, Email: u.Email}
}

// timeString formats a timestamp for the wire (RFC 3339, UTC).
func timeString(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func timePtrString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := timeString(*t)
	return &s
}
