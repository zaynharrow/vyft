package api

import (
	"net/http"
	"sort"
	"strings"
	"time"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	vyftv1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"

	"github.com/zaynharrow/vyft/apps/backend/internal/platform/apierr"
	"github.com/zaynharrow/vyft/apps/backend/internal/platform/httpx"
)

type ProjectResponse struct {
	Name      string                     `json:"name"`
	CreatedAt time.Time                  `json:"createdAt"`
	Spec      vyftv1alpha1.ProjectSpec   `json:"spec"`
	Status    vyftv1alpha1.ProjectStatus `json:"status"`
}

func toProjectResponse(p *vyftv1alpha1.Project) ProjectResponse {
	return ProjectResponse{
		Name:      p.Name,
		CreatedAt: p.CreationTimestamp.Time,
		Spec:      p.Spec,
		Status:    p.Status,
	}
}

func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request) error {
	var list vyftv1alpha1.ProjectList
	if err := h.k8s.List(r.Context(), &list); err != nil {
		return apierr.FromKube(err)
	}
	out := make([]ProjectResponse, 0, len(list.Items))
	for i := range list.Items {
		out = append(out, toProjectResponse(&list.Items[i]))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type createProjectRequest struct {
	Name                     string                `json:"name"`
	DisplayName              string                `json:"displayName,omitempty"`
	Variables                []vyftv1alpha1.EnvVar `json:"variables,omitempty"`
	CreateDefaultEnvironment *bool                 `json:"createDefaultEnvironment,omitempty"`
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request) error {
	var req createProjectRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	name := strings.TrimSpace(strings.ToLower(req.Name))
	if name == "" {
		return apierr.BadRequest("name is required")
	}

	proj := &vyftv1alpha1.Project{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: vyftv1alpha1.ProjectSpec{
			DisplayName: strings.TrimSpace(req.DisplayName),
			Variables:   req.Variables,
		},
	}
	if err := h.k8s.Create(r.Context(), proj); err != nil {
		return apierr.FromKube(err)
	}

	createDefault := req.CreateDefaultEnvironment == nil || *req.CreateDefaultEnvironment
	if createDefault {
		env := &vyftv1alpha1.Environment{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-production"},
			Spec: vyftv1alpha1.EnvironmentSpec{
				Project:     name,
				DisplayName: "Production",
			},
		}
		if err := h.k8s.Create(r.Context(), env); err != nil && !k8serrors.IsAlreadyExists(err) {
			return apierr.FromKube(err)
		}
	}

	httpx.WriteJSON(w, http.StatusCreated, toProjectResponse(proj))
	return nil
}

func (h *Handler) getProject(w http.ResponseWriter, r *http.Request) error {
	name, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	proj, err := h.requireProject(r.Context(), name)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, toProjectResponse(proj))
	return nil
}

type patchProjectRequest struct {
	DisplayName *string                `json:"displayName,omitempty"`
	Variables   *[]vyftv1alpha1.EnvVar `json:"variables,omitempty"`
}

func (h *Handler) patchProject(w http.ResponseWriter, r *http.Request) error {
	name, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	var req patchProjectRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	proj, err := h.requireProject(r.Context(), name)
	if err != nil {
		return err
	}
	if req.DisplayName != nil {
		proj.Spec.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.Variables != nil {
		proj.Spec.Variables = *req.Variables
	}
	if err := h.k8s.Update(r.Context(), proj); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toProjectResponse(proj))
	return nil
}

func (h *Handler) deleteProject(w http.ResponseWriter, r *http.Request) error {
	name, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	proj, err := h.requireProject(r.Context(), name)
	if err != nil {
		return err
	}
	if err := h.k8s.Delete(r.Context(), proj); err != nil {
		return apierr.FromKube(err)
	}
	httpx.NoContent(w)
	return nil
}
