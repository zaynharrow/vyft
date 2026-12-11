// Package api implements the stateless HTTP JSON and SSE handlers backed by
// Kubernetes vyft.dev/v1alpha1 CRDs, Secrets, Pod logs, and Events.
package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"

	vyftv1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"

	"github.com/zaynharrow/vyft/apps/backend/internal/platform/apierr"
	"github.com/zaynharrow/vyft/apps/backend/internal/platform/httpx"
)

const (
	annotationUIPosition = "vyft.dev/ui-position"
	labelSecretType      = "vyft.dev/secret-type"
	secretTypeRegistry   = "registry"
)

// Position holds optional canvas coordinates stored in a Service annotation.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Handler serves the Vyft BFF REST and SSE endpoints.
type Handler struct {
	k8s        client.WithWatch
	cs         kubernetes.Interface
	operatorNS string
}

// New creates a Handler backed by the given Kubernetes clients.
func New(k8s client.WithWatch, cs kubernetes.Interface, operatorNamespace string) *Handler {
	if operatorNamespace == "" {
		operatorNamespace = "vyft"
	}
	return &Handler{k8s: k8s, cs: cs, operatorNS: operatorNamespace}
}

// Register mounts all REST and SSE endpoints on mux.
func (h *Handler) Register(mux *http.ServeMux) {
	// Projects
	mux.HandleFunc("GET /api/projects", h.wrap(h.listProjects))
	mux.HandleFunc("POST /api/projects", h.wrap(h.createProject))
	mux.HandleFunc("GET /api/projects/{project}", h.wrap(h.getProject))
	mux.HandleFunc("PATCH /api/projects/{project}", h.wrap(h.patchProject))
	mux.HandleFunc("DELETE /api/projects/{project}", h.wrap(h.deleteProject))

	// Environments
	mux.HandleFunc("GET /api/projects/{project}/environments", h.wrap(h.listEnvironments))
	mux.HandleFunc("POST /api/projects/{project}/environments", h.wrap(h.createEnvironment))
	mux.HandleFunc("GET /api/projects/{project}/environments/{env}", h.wrap(h.getEnvironment))
	mux.HandleFunc("PATCH /api/projects/{project}/environments/{env}", h.wrap(h.patchEnvironment))
	mux.HandleFunc("DELETE /api/projects/{project}/environments/{env}", h.wrap(h.deleteEnvironment))

	// Services
	mux.HandleFunc("GET /api/projects/{project}/services", h.wrap(h.listServices))
	mux.HandleFunc("POST /api/projects/{project}/services", h.wrap(h.createService))
	mux.HandleFunc("GET /api/projects/{project}/services/{service}", h.wrap(h.getService))
	mux.HandleFunc("PATCH /api/projects/{project}/services/{service}", h.wrap(h.patchService))
	mux.HandleFunc("DELETE /api/projects/{project}/services/{service}", h.wrap(h.deleteService))

	// ServiceInstances
	mux.HandleFunc("GET /api/projects/{project}/environments/{env}/instances", h.wrap(h.listInstances))
	mux.HandleFunc("GET /api/projects/{project}/environments/{env}/instances/{service}", h.wrap(h.getInstance))
	mux.HandleFunc("PATCH /api/projects/{project}/environments/{env}/instances/{service}", h.wrap(h.patchInstance))
	mux.HandleFunc("POST /api/projects/{project}/environments/{env}/instances/{service}/redeploy", h.wrap(h.redeployInstance))
	mux.HandleFunc("POST /api/projects/{project}/environments/{env}/instances/{service}/promote", h.wrap(h.promoteInstance))

	// Registries (pull Secrets in operator namespace)
	mux.HandleFunc("GET /api/registries", h.wrap(h.listRegistries))
	mux.HandleFunc("POST /api/registries", h.wrap(h.upsertRegistry))
	mux.HandleFunc("DELETE /api/registries/{name}", h.wrap(h.deleteRegistry))

	// Environment Secrets (for secretRef env vars)
	mux.HandleFunc("GET /api/projects/{project}/environments/{env}/secrets", h.wrap(h.listEnvSecrets))
	mux.HandleFunc("PUT /api/projects/{project}/environments/{env}/secrets/{name}", h.wrap(h.upsertEnvSecret))
	mux.HandleFunc("DELETE /api/projects/{project}/environments/{env}/secrets/{name}", h.wrap(h.deleteEnvSecret))

	// Observability (K8s-native pod logs + events)
	mux.HandleFunc("GET /api/projects/{project}/environments/{env}/services/{service}/logs", h.wrap(h.tailServiceLogs))
	mux.HandleFunc("GET /api/projects/{project}/environments/{env}/services/{service}/events", h.wrap(h.listServiceEvents))

	// SSE streams
	mux.HandleFunc("GET /api/sse/projects/{project}/environments/{env}/status", h.streamEnvStatus)
	mux.HandleFunc("GET /api/sse/projects/{project}/environments/{env}/services/{service}/events", h.streamServiceEvents)
}

func (h *Handler) wrap(fn func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.k8s == nil {
			httpx.WriteError(w, r, apierr.ServiceUnavailable("kubernetes client unavailable"))
			return
		}
		if err := fn(w, r); err != nil {
			httpx.WriteError(w, r, err)
		}
	}
}

func (h *Handler) requireProject(ctx context.Context, name string) (*vyftv1alpha1.Project, error) {
	var p vyftv1alpha1.Project
	if err := h.k8s.Get(ctx, client.ObjectKey{Name: name}, &p); err != nil {
		return nil, apierr.FromKube(err)
	}
	return &p, nil
}

func (h *Handler) requireEnvironment(ctx context.Context, project, env string) (*vyftv1alpha1.Environment, error) {
	var e vyftv1alpha1.Environment
	if err := h.k8s.Get(ctx, client.ObjectKey{Name: env}, &e); err != nil {
		return nil, apierr.FromKube(err)
	}
	if e.Spec.Project != project {
		return nil, apierr.NotFound(fmt.Sprintf("environment %q not found in project %q", env, project))
	}
	return &e, nil
}

func (h *Handler) requireService(ctx context.Context, project, service string) (*vyftv1alpha1.Service, error) {
	var s vyftv1alpha1.Service
	if err := h.k8s.Get(ctx, client.ObjectKey{Name: service}, &s); err != nil {
		return nil, apierr.FromKube(err)
	}
	if s.Spec.Project != project {
		return nil, apierr.NotFound(fmt.Sprintf("service %q not found in project %q", service, project))
	}
	return &s, nil
}

// prefixedName ensures Environment and Service names start with "<project>-"
// as required by the operator's CEL rules.
func prefixedName(project, raw string) string {
	clean := strings.TrimSpace(strings.ToLower(raw))
	prefix := project + "-"
	if strings.HasPrefix(clean, prefix) {
		return clean
	}
	return prefix + clean
}

func parsePosition(annotations map[string]string) *Position {
	raw, ok := annotations[annotationUIPosition]
	if !ok || raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) != 2 {
		return nil
	}
	x, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil {
		return nil
	}
	return &Position{X: x, Y: y}
}

func formatPosition(p Position) string {
	return fmt.Sprintf("%.2f,%.2f", p.X, p.Y)
}
