// Package httpapi is the HTTP surface of the backend: routing, middleware,
// request/response DTOs and handlers. Handlers are deliberately thin - decode,
// validate, call a service, encode - so business rules stay testable without
// HTTP and HTTP behaviour stays testable without business rules.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/s7-project/mockinterview-initial/backend/internal/auth"
	"github.com/s7-project/mockinterview-initial/backend/internal/config"
	"github.com/s7-project/mockinterview-initial/backend/internal/mlengine"
	"github.com/s7-project/mockinterview-initial/backend/internal/service"
)

// Version is reported by /healthz.
const Version = "1.0.0"

// Server wires the services to the HTTP layer.
type Server struct {
	cfg        config.Config
	tokens     *auth.Tokens
	auth       *service.AuthService
	interviews *service.InterviewService
	ml         *mlengine.Client
	pingDB     func() error // db liveness for /healthz (injected for tests)
	logger     *slog.Logger
}

// Deps are the collaborators NewServer needs.
type Deps struct {
	Config      config.Config
	Tokens      *auth.Tokens
	AuthService *service.AuthService
	Interviews  *service.InterviewService
	ML          *mlengine.Client
	Logger      *slog.Logger
	PingDB      func() error // db liveness for /healthz
}

// NewServer builds the fully-wrapped HTTP handler.
func NewServer(deps Deps) http.Handler {
	s := &Server{
		cfg:        deps.Config,
		tokens:     deps.Tokens,
		auth:       deps.AuthService,
		interviews: deps.Interviews,
		ml:         deps.ML,
		logger:     deps.Logger,
		pingDB:     deps.PingDB,
	}
	var handler http.Handler = s.routes()
	handler = s.cors(handler)
	handler = recoverer(deps.Logger, handler)
	handler = requestLogger(deps.Logger, handler)
	return handler
}
