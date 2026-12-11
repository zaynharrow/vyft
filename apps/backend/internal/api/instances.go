package api

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/google/uuid"
	"sigs.k8s.io/controller-runtime/pkg/client"

	vyftv1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"

	"github.com/zaynharrow/vyft/apps/backend/internal/platform/apierr"
	"github.com/zaynharrow/vyft/apps/backend/internal/platform/httpx"
)

type ServiceInstanceResponse struct {
	Name      string                             `json:"name"`
	Namespace string                             `json:"namespace"`
	CreatedAt time.Time                          `json:"createdAt"`
	Spec      vyftv1alpha1.ServiceInstanceSpec   `json:"spec"`
	Status    vyftv1alpha1.ServiceInstanceStatus `json:"status"`
}

func toInstanceResponse(si *vyftv1alpha1.ServiceInstance) ServiceInstanceResponse {
	return ServiceInstanceResponse{
		Name:      si.Name,
		Namespace: si.Namespace,
		CreatedAt: si.CreationTimestamp.Time,
		Spec:      si.Spec,
		Status:    si.Status,
	}
}

func (h *Handler) listInstances(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		return err
	}
	if _, err := h.requireEnvironment(r.Context(), project, envName); err != nil {
		return err
	}
	var list vyftv1alpha1.ServiceInstanceList
	if err := h.k8s.List(r.Context(), &list, client.InNamespace(envName)); err != nil {
		return apierr.FromKube(err)
	}
	out := make([]ServiceInstanceResponse, 0, len(list.Items))
	for i := range list.Items {
		out = append(out, toInstanceResponse(&list.Items[i]))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (h *Handler) getInstance(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		return err
	}
	serviceName, err := httpx.PathString(r, "service")
	if err != nil {
		return err
	}
	if _, err := h.requireEnvironment(r.Context(), project, envName); err != nil {
		return err
	}
	var si vyftv1alpha1.ServiceInstance
	if err := h.k8s.Get(r.Context(), client.ObjectKey{Namespace: envName, Name: serviceName}, &si); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toInstanceResponse(&si))
	return nil
}

type patchInstanceRequest struct {
	Release        *vyftv1alpha1.Release   `json:"release,omitempty"`
	Replicas       *int32                  `json:"replicas,omitempty"`
	ClearReplicas  bool                    `json:"clearReplicas,omitempty"`
	Resources      *vyftv1alpha1.Resources `json:"resources,omitempty"`
	ClearResources bool                    `json:"clearResources,omitempty"`
	Env            *[]vyftv1alpha1.EnvVar  `json:"env,omitempty"`
	Domains        *[]string               `json:"domains,omitempty"`
}

func (h *Handler) patchInstance(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		return err
	}
	serviceName, err := httpx.PathString(r, "service")
	if err != nil {
		return err
	}
	if _, err := h.requireEnvironment(r.Context(), project, envName); err != nil {
		return err
	}
	var req patchInstanceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}

	var si vyftv1alpha1.ServiceInstance
	if err := h.k8s.Get(r.Context(), client.ObjectKey{Namespace: envName, Name: serviceName}, &si); err != nil {
		return apierr.FromKube(err)
	}

	if req.Release != nil {
		si.Spec.Release = *req.Release
	}
	if req.ClearReplicas {
		si.Spec.Replicas = nil
	} else if req.Replicas != nil {
		si.Spec.Replicas = req.Replicas
	}
	if req.ClearResources {
		si.Spec.Resources = nil
	} else if req.Resources != nil {
		si.Spec.Resources = req.Resources
	}
	if req.Env != nil {
		si.Spec.Env = *req.Env
	}
	if req.Domains != nil {
		si.Spec.Domains = *req.Domains
	}

	if err := h.k8s.Update(r.Context(), &si); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toInstanceResponse(&si))
	return nil
}

// redeployInstance stamps vyft.dev/resolve-requested with a fresh UUID so the
// operator re-resolves the tracked tag and rolls out any new digest.
func (h *Handler) redeployInstance(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		return err
	}
	serviceName, err := httpx.PathString(r, "service")
	if err != nil {
		return err
	}
	if _, err := h.requireEnvironment(r.Context(), project, envName); err != nil {
		return err
	}

	var si vyftv1alpha1.ServiceInstance
	if err := h.k8s.Get(r.Context(), client.ObjectKey{Namespace: envName, Name: serviceName}, &si); err != nil {
		return apierr.FromKube(err)
	}
	if si.Annotations == nil {
		si.Annotations = map[string]string{}
	}
	si.Annotations[vyftv1alpha1.AnnotationResolveRequested] = uuid.NewString()

	if err := h.k8s.Update(r.Context(), &si); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toInstanceResponse(&si))
	return nil
}

type promoteInstanceRequest struct {
	FromEnvironment string `json:"fromEnvironment"`
}

// promoteInstance pins the target environment's ServiceInstance to the exact
// digest currently running in fromEnvironment.
func (h *Handler) promoteInstance(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	targetEnv, err := httpx.PathString(r, "env")
	if err != nil {
		return err
	}
	serviceName, err := httpx.PathString(r, "service")
	if err != nil {
		return err
	}
	var req promoteInstanceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if req.FromEnvironment == "" {
		return apierr.BadRequest("fromEnvironment is required")
	}
	if _, err := h.requireEnvironment(r.Context(), project, targetEnv); err != nil {
		return err
	}
	if _, err := h.requireEnvironment(r.Context(), project, req.FromEnvironment); err != nil {
		return err
	}

	var src vyftv1alpha1.ServiceInstance
	if err := h.k8s.Get(r.Context(), client.ObjectKey{Namespace: req.FromEnvironment, Name: serviceName}, &src); err != nil {
		return apierr.FromKube(err)
	}
	if src.Status.Digest == "" {
		return apierr.Conflict(fmt.Sprintf("service %q in %q has no resolved digest to promote", serviceName, req.FromEnvironment))
	}

	var dst vyftv1alpha1.ServiceInstance
	if err := h.k8s.Get(r.Context(), client.ObjectKey{Namespace: targetEnv, Name: serviceName}, &dst); err != nil {
		return apierr.FromKube(err)
	}
	dst.Spec.Release = vyftv1alpha1.Release{
		Type:   vyftv1alpha1.ReleasePin,
		Config: &vyftv1alpha1.ReleaseConfig{Digest: src.Status.Digest},
	}
	if err := h.k8s.Update(r.Context(), &dst); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toInstanceResponse(&dst))
	return nil
}
