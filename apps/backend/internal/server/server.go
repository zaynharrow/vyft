package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/zaynharrow/vyft/apps/backend/internal/api"
	"github.com/zaynharrow/vyft/apps/backend/internal/kube"
	"github.com/zaynharrow/vyft/apps/backend/internal/web"
)

func Run(ctx context.Context) error {
	cfg := LoadConfig()

	var (
		k8s client.WithWatch
		cs  kubernetes.Interface
	)
	clients, err := kube.Connect(cfg.KubeconfigPath)
	if err != nil {
		slog.Warn("kubernetes unavailable; API endpoints will return 503", "error", err)
	} else {
		k8s = clients.Client
		cs = clients.Clientset
	}

	srv := New(cfg, k8s, cs)
	slog.Info("backend listening",
		"addr", cfg.Addr,
		"basic_auth", cfg.BasicAuthPass != "",
		"operator_namespace", cfg.OperatorNamespace,
	)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		slog.Info("backend shutting down", "timeout", cfg.ShutdownTimeout)
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		err := <-errCh
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func New(cfg Config, k8s client.WithWatch, cs kubernetes.Interface) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	api.New(k8s, cs, cfg.OperatorNamespace).Register(mux)
	mux.Handle("/", web.NewStaticHandler())

	handler := basicAuth(cfg.BasicAuthUser, cfg.BasicAuthPass, mux)

	return &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
