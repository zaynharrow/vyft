package api

import (
	"net/http"
	"sort"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	vyftv1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"

	"github.com/zaynharrow/vyft/apps/backend/internal/platform/apierr"
	"github.com/zaynharrow/vyft/apps/backend/internal/platform/httpx"
)

type EnvironmentResponse struct {
	Name      string                         `json:"name"`
	CreatedAt time.Time                      `json:"createdAt"`
	Spec      vyftv1alpha1.EnvironmentSpec   `json:"spec"`
	Status    vyftv1alpha1.EnvironmentStatus `json:"status"`
}

func toEnvironmentResponse(e *vyftv1alpha1.Environment) EnvironmentResponse {
	return EnvironmentResponse{
		Name:      e.Name,
		CreatedAt: e.CreationTimestamp.Time,
		Spec:      e.Spec,
		Status:    e.Status,
	}
}

func (h *Handler) listEnvironments(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	if _, err := h.requireProject(r.Context(), project); err != nil {
		return err
	}
	var list vyftv1alpha1.EnvironmentList
	if err := h.k8s.List(r.Context(), &list); err != nil {
		return apierr.FromKube(err)
	}
	out := make([]EnvironmentResponse, 0)
	for i := range list.Items {
		if list.Items[i].Spec.Project == project {
			out = append(out, toEnvironmentResponse(&list.Items[i]))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type createEnvironmentRequest struct {
	Name        string                `json:"name"`
	DisplayName string                `json:"displayName,omitempty"`
	Variables   []vyftv1alpha1.EnvVar `json:"variables,omitempty"`
}

func (h *Handler) createEnvironment(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	if _, err := h.requireProject(r.Context(), project); err != nil {
		return err
	}
	var req createEnvironmentRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if strings.TrimSpace(req.Name) == "" {
		return apierr.BadRequest("name is required")
	}

	env := &vyftv1alpha1.Environment{
		ObjectMeta: metav1.ObjectMeta{Name: prefixedName(project, req.Name)},
		Spec: vyftv1alpha1.EnvironmentSpec{
			Project:     project,
			DisplayName: strings.TrimSpace(req.DisplayName),
			Variables:   req.Variables,
		},
	}
	if err := h.k8s.Create(r.Context(), env); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusCreated, toEnvironmentResponse(env))
	return nil
}

func (h *Handler) getEnvironment(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		return err
	}
	env, err := h.requireEnvironment(r.Context(), project, envName)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, toEnvironmentResponse(env))
	return nil
}

type patchEnvironmentRequest struct {
	DisplayName *string                `json:"displayName,omitempty"`
	Variables   *[]vyftv1alpha1.EnvVar `json:"variables,omitempty"`
}

func (h *Handler) patchEnvironment(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		return err
	}
	var req patchEnvironmentRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	env, err := h.requireEnvironment(r.Context(), project, envName)
	if err != nil {
		return err
	}
	if req.DisplayName != nil {
		env.Spec.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.Variables != nil {
		env.Spec.Variables = *req.Variables
	}
	if err := h.k8s.Update(r.Context(), env); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toEnvironmentResponse(env))
	return nil
}

func (h *Handler) deleteEnvironment(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		return err
	}
	env, err := h.requireEnvironment(r.Context(), project, envName)
	if err != nil {
		return err
	}
	if err := h.k8s.Delete(r.Context(), env); err != nil {
		return apierr.FromKube(err)
	}
	httpx.NoContent(w)
	return nil
}
