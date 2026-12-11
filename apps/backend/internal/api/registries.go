package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/zaynharrow/vyft/apps/backend/internal/platform/apierr"
	"github.com/zaynharrow/vyft/apps/backend/internal/platform/httpx"
)

type RegistryResponse struct {
	Name      string    `json:"name"`
	Server    string    `json:"server"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"createdAt"`
}

type dockerConfig struct {
	Auths map[string]dockerAuthEntry `json:"auths"`
}

type dockerAuthEntry struct {
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Auth     string `json:"auth,omitempty"`
}

func (h *Handler) listRegistries(w http.ResponseWriter, r *http.Request) error {
	var list corev1.SecretList
	if err := h.k8s.List(r.Context(), &list, client.InNamespace(h.operatorNS)); err != nil {
		return apierr.FromKube(err)
	}
	out := make([]RegistryResponse, 0)
	for i := range list.Items {
		s := &list.Items[i]
		if s.Type != corev1.SecretTypeDockerConfigJson {
			continue
		}
		server, username := parseDockerConfig(s.Data[corev1.DockerConfigJsonKey])
		out = append(out, RegistryResponse{
			Name:      s.Name,
			Server:    server,
			Username:  username,
			CreatedAt: s.CreationTimestamp.Time,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type upsertRegistryRequest struct {
	Name     string `json:"name"`
	Server   string `json:"server"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *Handler) upsertRegistry(w http.ResponseWriter, r *http.Request) error {
	var req upsertRegistryRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	name := strings.TrimSpace(strings.ToLower(req.Name))
	server := strings.TrimSpace(req.Server)
	username := strings.TrimSpace(req.Username)
	if name == "" || server == "" || username == "" || req.Password == "" {
		return apierr.BadRequest("name, server, username, and password are required")
	}

	rawCfg, err := json.Marshal(dockerConfig{
		Auths: map[string]dockerAuthEntry{
			server: {
				Username: username,
				Password: req.Password,
				Auth:     base64.StdEncoding.EncodeToString([]byte(username + ":" + req.Password)),
			},
		},
	})
	if err != nil {
		return apierr.Internal(err)
	}

	var existing corev1.Secret
	err = h.k8s.Get(r.Context(), client.ObjectKey{Namespace: h.operatorNS, Name: name}, &existing)
	if err == nil {
		if existing.Type != corev1.SecretTypeDockerConfigJson {
			return apierr.Conflict("secret with that name already exists with a different type")
		}
		if existing.Labels == nil {
			existing.Labels = map[string]string{}
		}
		existing.Labels[labelSecretType] = secretTypeRegistry
		existing.Data = map[string][]byte{corev1.DockerConfigJsonKey: rawCfg}
		if err := h.k8s.Update(r.Context(), &existing); err != nil {
			return apierr.FromKube(err)
		}
		httpx.WriteJSON(w, http.StatusOK, RegistryResponse{
			Name:      existing.Name,
			Server:    server,
			Username:  username,
			CreatedAt: existing.CreationTimestamp.Time,
		})
		return nil
	}
	if !k8serrors.IsNotFound(err) {
		return apierr.FromKube(err)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: h.operatorNS,
			Labels:    map[string]string{labelSecretType: secretTypeRegistry},
		},
		Type: corev1.SecretTypeDockerConfigJson,
		Data: map[string][]byte{corev1.DockerConfigJsonKey: rawCfg},
	}
	if err := h.k8s.Create(r.Context(), secret); err != nil {
		return apierr.FromKube(err)
	}
	httpx.WriteJSON(w, http.StatusCreated, RegistryResponse{
		Name:      secret.Name,
		Server:    server,
		Username:  username,
		CreatedAt: secret.CreationTimestamp.Time,
	})
	return nil
}

func (h *Handler) deleteRegistry(w http.ResponseWriter, r *http.Request) error {
	name, err := httpx.PathString(r, "name")
	if err != nil {
		return err
	}
	var existing corev1.Secret
	if err := h.k8s.Get(r.Context(), client.ObjectKey{Namespace: h.operatorNS, Name: name}, &existing); err != nil {
		return apierr.FromKube(err)
	}
	if existing.Type != corev1.SecretTypeDockerConfigJson {
		return apierr.NotFound("registry secret not found")
	}
	if err := h.k8s.Delete(r.Context(), &existing); err != nil {
		return apierr.FromKube(err)
	}
	httpx.NoContent(w)
	return nil
}

func parseDockerConfig(raw []byte) (server, username string) {
	if len(raw) == 0 {
		return "", ""
	}
	var cfg dockerConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || len(cfg.Auths) == 0 {
		return "", ""
	}
	servers := make([]string, 0, len(cfg.Auths))
	for s := range cfg.Auths {
		servers = append(servers, s)
	}
	sort.Strings(servers)
	first := servers[0]
	entry := cfg.Auths[first]
	user := entry.Username
	if user == "" && entry.Auth != "" {
		if decoded, err := base64.StdEncoding.DecodeString(entry.Auth); err == nil {
			if u, _, ok := strings.Cut(string(decoded), ":"); ok {
				user = u
			}
		}
	}
	return first, user
}
