package webhook

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// Server serves the Receiver. It runs on every replica, not only the leader:
// it only writes idempotent annotations.
type Server struct {
	Addr     string
	Receiver *Receiver
}

// Start serves until ctx is done.
func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.Handle(Path, s.Receiver)
	srv := &http.Server{
		Addr:              s.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// NeedLeaderElection is false so every replica serves webhooks.
func (s *Server) NeedLeaderElection() bool {
	return false
}
