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

type ServiceResponse struct {
	Name      string                     `json:"name"`
	CreatedAt time.Time                  `json:"createdAt"`
	Position  *Position                  `json:"position,omitempty"`
	Spec      vyftv1alpha1.ServiceSpec   `json:"spec"`
	Status    vyftv1alpha1.ServiceStatus `json:"status"`
}

func toServiceResponse(s *vyftv1alpha1.Service) ServiceResponse {
	return ServiceResponse{
		Name:      s.Name,
		CreatedAt: s.CreationTimestamp.Time,
		Position:  parsePosition(s.Annotations),
		Spec:      s.Spec,
		Status:    s.Status,
	}
}

func (h *Handler) listServices(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	if _, err := h.requireProject(r.Context(), project); err != nil {
		return err
	}
	var list vyftv1alpha1.ServiceList
	if err := h.k8s.List(r.Context(), &list); err != nil {
		return apierr.FromKube(err)
	}
	out := make([]ServiceResponse, 0)
	for i := range list.Items {
		if list.Items[i].Spec.Project == project {
			out = append(out, toServiceResponse(&list.Items[i]))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type createServiceRequest struct {
	Name        string                    `json:"name"`
	DisplayName string                    `json:"displayName,omitempty"`
	Position    *Position                 `json:"position,omitempty"`
	Source      vyftv1alpha1.Source       `json:"source"`
	Port        int32                     `json:"port"`
	HealthCheck *vyftv1alpha1.HealthCheck `json:"healthCheck,omitempty"`
	Replicas    *int32                    `json:"replicas,omitempty"`
	Resources   *vyftv1alpha1.Resources   `json:"resources,omitempty"`
	Env         []vyftv1alpha1.EnvVar     `json:"env,omitempty"`
}

func (h *Handler) createService(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	if _, err := h.requireProject(r.Context(), project); err != nil {
		return err
	}
	var req createServiceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if strings.TrimSpace(req.Name) == "" {
		return apierr.BadRequest("name is required")
	}

	var annotations map[string]string
	if req.Position != nil {
		annotations = map[string]string{annotationUIPosition: formatPosition(*req.Position)}
	}
	if req.Source.Type == "" {
		req.Source.Type = vyftv1alpha1.SourceGitHub
	}

	svc := &vyftv1alpha1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:        prefixedName(project, req.Name),
			Annotations: annotations,
		},
		Spec: vyftv1alpha1.ServiceSpec{
			Project:     project,
			DisplayName: strings.TrimSpace(req.DisplayName),
			Source:      req.Source,
			Port:        req.Port,
			HealthCheck: req.HealthCheck,
			Replicas:    req.Replicas,
			Resources:   req.Resources,
			Env:         req.Env,
		},
	}
	if err := h.k8s.Create(r.Context(), svc); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusCreated, toServiceResponse(svc))
	return nil
}

func (h *Handler) getService(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	name, err := httpx.PathString(r, "service")
	if err != nil {
		return err
	}
	svc, err := h.requireService(r.Context(), project, name)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, toServiceResponse(svc))
	return nil
}

type patchServiceRequest struct {
	DisplayName      *string                   `json:"displayName,omitempty"`
	Position         *Position                 `json:"position,omitempty"`
	Source           *vyftv1alpha1.Source      `json:"source,omitempty"`
	Port             *int32                    `json:"port,omitempty"`
	HealthCheck      *vyftv1alpha1.HealthCheck `json:"healthCheck,omitempty"`
	ClearHealthCheck bool                      `json:"clearHealthCheck,omitempty"`
	Replicas         *int32                    `json:"replicas,omitempty"`
	Resources        *vyftv1alpha1.Resources   `json:"resources,omitempty"`
	ClearResources   bool                      `json:"clearResources,omitempty"`
	Env              *[]vyftv1alpha1.EnvVar    `json:"env,omitempty"`
}

func (h *Handler) patchService(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	name, err := httpx.PathString(r, "service")
	if err != nil {
		return err
	}
	var req patchServiceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	svc, err := h.requireService(r.Context(), project, name)
	if err != nil {
		return err
	}

	if req.DisplayName != nil {
		svc.Spec.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.Position != nil {
		if svc.Annotations == nil {
			svc.Annotations = map[string]string{}
		}
		svc.Annotations[annotationUIPosition] = formatPosition(*req.Position)
	}
	if req.Source != nil {
		src := *req.Source
		if src.Type == "" {
			src.Type = vyftv1alpha1.SourceGitHub
		}
		svc.Spec.Source = src
	}
	if req.Port != nil {
		svc.Spec.Port = *req.Port
	}
	if req.ClearHealthCheck {
		svc.Spec.HealthCheck = nil
	} else if req.HealthCheck != nil {
		svc.Spec.HealthCheck = req.HealthCheck
	}
	if req.Replicas != nil {
		svc.Spec.Replicas = req.Replicas
	}
	if req.ClearResources {
		svc.Spec.Resources = nil
	} else if req.Resources != nil {
		svc.Spec.Resources = req.Resources
	}
	if req.Env != nil {
		svc.Spec.Env = *req.Env
	}

	if err := h.k8s.Update(r.Context(), svc); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toServiceResponse(svc))
	return nil
}

func (h *Handler) deleteService(w http.ResponseWriter, r *http.Request) error {
	project, err := httpx.PathString(r, "project")
	if err != nil {
		return err
	}
	name, err := httpx.PathString(r, "service")
	if err != nil {
		return err
	}
	svc, err := h.requireService(r.Context(), project, name)
	if err != nil {
		return err
	}
	if err := h.k8s.Delete(r.Context(), svc); err != nil {
		return apierr.FromKube(err)
	}
	httpx.NoContent(w)
	return nil
}
