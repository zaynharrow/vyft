package api

import (
	"context"
	"net/http"

	"github.com/zaynharrow/vyft/apps/backend/internal/authz"
	"github.com/zaynharrow/vyft/apps/backend/internal/platform/httpx"
)

// The UI hides or disables actions the identity cannot do. These tables map
// the actions it asks about to the same rules the routes enforce, so the two
// cannot drift apart. The routes stay the authority.
var (
	globalCapabilities = map[string]rule{
		"projects.create":   createProjects,
		"registries.manage": createSharedSecrets,
	}
	projectCapabilities = map[string]rule{
		"project.update":      updateProject,
		"project.delete":      deleteProject,
		"environments.create": createEnvironments,
		"environments.delete": deleteEnvironments,
		"services.create":     createServices,
		"services.update":     patchServices,
		"services.delete":     deleteServices,
		"registries.manage":   createProjectSecrets,
	}
	environmentCapabilities = map[string]rule{
		"environment.update": updateEnvironment,
		"instances.deploy":   deployInstances,
		"instances.scale":    scaleInstances,
		"instances.update":   patchInstances,
		"secrets.list":       listEnvSecrets,
		"secrets.manage":     createEnvSecrets,
		"logs.read":          readLogs,
	}
)

// GlobalCapabilities reports what id may do outside any project.
func (h *Handler) GlobalCapabilities(ctx context.Context, id authz.Identity) (map[string]bool, error) {
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	return h.evaluate(r, id, globalCapabilities)
}

// projectCapabilities reports what the identity may do in a project and, with
// ?environment=<name>, in one of its environments.
func (h *Handler) projectCapabilities(w http.ResponseWriter, r *http.Request) error {
	caps, err := h.evaluate(r, identity(r.Context()), projectCapabilities)
	if err != nil {
		return err
	}
	if r.URL.Query().Get("environment") != "" {
		envCaps, err := h.evaluate(r, identity(r.Context()), environmentCapabilities)
		if err != nil {
			return err
		}
		for k, v := range envCaps {
			caps[k] = v
		}
	}
	httpx.WriteJSON(w, http.StatusOK, caps)
	return nil
}

func (h *Handler) evaluate(r *http.Request, id authz.Identity, rules map[string]rule) (map[string]bool, error) {
	out := make(map[string]bool, len(rules))
	for name, rl := range rules {
		c := rl.check(r, h.operatorNS)
		// Ask about the kind of object, not one named object.
		c.Name = ""
		ok, err := h.az.Allowed(r.Context(), id, c)
		if err != nil {
			return nil, wrapAuthz(err)
		}
		out[name] = ok
	}
	return out, nil
}
