package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	vyftv1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"

	"github.com/zaynharrow/vyft/apps/backend/internal/api"
	"github.com/zaynharrow/vyft/apps/backend/internal/kube"
)

func newTestServer(t *testing.T, objs ...client.Object) (*http.ServeMux, client.WithWatch, *k8sfake.Clientset) {
	t.Helper()
	scheme := kube.NewScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	cs := k8sfake.NewClientset()
	mux := http.NewServeMux()
	api.New(cl, cs, "vyft").Register(mux)
	return mux, cl, cs
}

func doJSON(t *testing.T, mux http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestProjectsAndEnvironmentsCRUD(t *testing.T) {
	mux, cl, _ := newTestServer(t)

	// Create project (auto-creates acme-production)
	rec := doJSON(t, mux, http.MethodPost, "/api/projects", map[string]any{
		"name":        "acme",
		"displayName": "Acme Corp",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Verify default environment was created
	var env vyftv1alpha1.Environment
	if err := cl.Get(context.Background(), client.ObjectKey{Name: "acme-production"}, &env); err != nil {
		t.Fatalf("expected default environment acme-production: %v", err)
	}

	// Create staging environment with short name -> auto-prefixed
	rec = doJSON(t, mux, http.MethodPost, "/api/projects/acme/environments", map[string]any{
		"name":        "staging",
		"displayName": "Staging",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create env status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var envResp api.EnvironmentResponse
	if err := json.NewDecoder(rec.Body).Decode(&envResp); err != nil {
		t.Fatalf("decode env: %v", err)
	}
	if envResp.Name != "acme-staging" {
		t.Fatalf("expected acme-staging, got %q", envResp.Name)
	}

	// List environments returns both sorted
	rec = doJSON(t, mux, http.MethodGet, "/api/projects/acme/environments", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list envs status = %d", rec.Code)
	}
	var envs []api.EnvironmentResponse
	if err := json.NewDecoder(rec.Body).Decode(&envs); err != nil {
		t.Fatalf("decode envs: %v", err)
	}
	if len(envs) != 2 || envs[0].Name != "acme-production" || envs[1].Name != "acme-staging" {
		t.Fatalf("unexpected envs: %+v", envs)
	}

	// Patch project variables
	val := "hello"
	rec = doJSON(t, mux, http.MethodPatch, "/api/projects/acme", map[string]any{
		"variables": []vyftv1alpha1.EnvVar{{Name: "GREETING", Value: &val}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch project status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Delete project
	rec = doJSON(t, mux, http.MethodDelete, "/api/projects/acme", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete project status = %d", rec.Code)
	}
}

func TestServicesAndInstancesFlow(t *testing.T) {
	proj := &vyftv1alpha1.Project{ObjectMeta: metav1.ObjectMeta{Name: "demo"}}
	staging := &vyftv1alpha1.Environment{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-staging"},
		Spec:       vyftv1alpha1.EnvironmentSpec{Project: "demo"},
	}
	prod := &vyftv1alpha1.Environment{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-production"},
		Spec:       vyftv1alpha1.EnvironmentSpec{Project: "demo"},
	}
	siStaging := &vyftv1alpha1.ServiceInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-api", Namespace: "demo-staging"},
		Spec:       vyftv1alpha1.ServiceInstanceSpec{Service: "demo-api", Release: vyftv1alpha1.Release{Type: vyftv1alpha1.ReleaseTrack}},
		Status: vyftv1alpha1.ServiceInstanceStatus{
			Phase:  vyftv1alpha1.PhaseRunning,
			Digest: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		},
	}
	siProd := &vyftv1alpha1.ServiceInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-api", Namespace: "demo-production"},
		Spec:       vyftv1alpha1.ServiceInstanceSpec{Service: "demo-api", Release: vyftv1alpha1.Release{Type: vyftv1alpha1.ReleaseTrack}},
	}

	mux, cl, _ := newTestServer(t, proj, staging, prod, siStaging, siProd)

	// Create service with position
	rec := doJSON(t, mux, http.MethodPost, "/api/projects/demo/services", map[string]any{
		"name":     "api",
		"position": map[string]float64{"x": 120, "y": 80},
		"port":     8080,
		"source": map[string]any{
			"type": "github",
			"config": map[string]any{
				"repo":  "demo/api",
				"image": "ghcr.io/demo/api",
				"tag":   "main",
			},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create service status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var svcResp api.ServiceResponse
	if err := json.NewDecoder(rec.Body).Decode(&svcResp); err != nil {
		t.Fatalf("decode service: %v", err)
	}
	if svcResp.Name != "demo-api" || svcResp.Position == nil || svcResp.Position.X != 120 || svcResp.Position.Y != 80 {
		t.Fatalf("unexpected service response: %+v", svcResp)
	}

	// Redeploy stamps resolve-requested annotation
	rec = doJSON(t, mux, http.MethodPost, "/api/projects/demo/environments/demo-staging/instances/demo-api/redeploy", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("redeploy status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var updatedStaging vyftv1alpha1.ServiceInstance
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "demo-staging", Name: "demo-api"}, &updatedStaging); err != nil {
		t.Fatalf("get staging instance: %v", err)
	}
	if updatedStaging.Annotations[vyftv1alpha1.AnnotationResolveRequested] == "" {
		t.Fatalf("expected resolve-requested annotation to be set")
	}

	// Promote staging -> production pins digest
	rec = doJSON(t, mux, http.MethodPost, "/api/projects/demo/environments/demo-production/instances/demo-api/promote", map[string]string{
		"fromEnvironment": "demo-staging",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("promote status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var updatedProd vyftv1alpha1.ServiceInstance
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "demo-production", Name: "demo-api"}, &updatedProd); err != nil {
		t.Fatalf("get prod instance: %v", err)
	}
	if updatedProd.Spec.Release.Type != vyftv1alpha1.ReleasePin ||
		updatedProd.Spec.Release.Config == nil ||
		updatedProd.Spec.Release.Config.Digest != siStaging.Status.Digest {
		t.Fatalf("unexpected release after promote: %+v", updatedProd.Spec.Release)
	}
}

func TestRegistriesNeverLeakPasswords(t *testing.T) {
	mux, _, _ := newTestServer(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/registries", map[string]string{
		"name":     "ghcr-pull",
		"server":   "ghcr.io",
		"username": "octocat",
		"password": "super-secret-token",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create registry status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "super-secret-token") {
		t.Fatalf("password leaked in create response")
	}

	rec = doJSON(t, mux, http.MethodGet, "/api/registries", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list registries status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "super-secret-token") {
		t.Fatalf("password leaked in list response")
	}
	var regs []api.RegistryResponse
	if err := json.NewDecoder(rec.Body).Decode(&regs); err != nil {
		t.Fatalf("decode registries: %v", err)
	}
	if len(regs) != 1 || regs[0].Name != "ghcr-pull" || regs[0].Server != "ghcr.io" || regs[0].Username != "octocat" {
		t.Fatalf("unexpected registries: %+v", regs)
	}
}

func TestEnvSecretsMaskValuesAndProtectOperatorSecrets(t *testing.T) {
	proj := &vyftv1alpha1.Project{ObjectMeta: metav1.ObjectMeta{Name: "demo"}}
	env := &vyftv1alpha1.Environment{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-production"},
		Spec:       vyftv1alpha1.EnvironmentSpec{Project: "demo"},
	}
	opSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vyftv1alpha1.EnvironmentVariablesSecret,
			Namespace: "demo-production",
			Labels:    map[string]string{vyftv1alpha1.LabelManagedBy: vyftv1alpha1.ManagedByValue},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{"FOO": []byte("bar")},
	}
	mux, _, _ := newTestServer(t, proj, env, opSecret)

	// Upsert user secret
	rec := doJSON(t, mux, http.MethodPut, "/api/projects/demo/environments/demo-production/secrets/app-secrets", map[string]any{
		"data": map[string]string{"API_KEY": "shhh-very-secret"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("upsert secret status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "shhh-very-secret") {
		t.Fatalf("secret value leaked in response")
	}

	// List hides operator-managed secret and omits values
	rec = doJSON(t, mux, http.MethodGet, "/api/projects/demo/environments/demo-production/secrets", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list secrets status = %d", rec.Code)
	}
	var secrets []api.EnvSecretResponse
	if err := json.NewDecoder(rec.Body).Decode(&secrets); err != nil {
		t.Fatalf("decode secrets: %v", err)
	}
	if len(secrets) != 1 || secrets[0].Name != "app-secrets" || len(secrets[0].Keys) != 1 || secrets[0].Keys[0] != "API_KEY" {
		t.Fatalf("unexpected secrets: %+v", secrets)
	}

	// Cannot delete operator-managed secret
	rec = doJSON(t, mux, http.MethodDelete, "/api/projects/demo/environments/demo-production/secrets/"+vyftv1alpha1.EnvironmentVariablesSecret, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting operator secret, got %d", rec.Code)
	}
}

func TestStatusSSEInitialSnapshot(t *testing.T) {
	proj := &vyftv1alpha1.Project{ObjectMeta: metav1.ObjectMeta{Name: "demo"}}
	env := &vyftv1alpha1.Environment{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-production"},
		Spec:       vyftv1alpha1.EnvironmentSpec{Project: "demo"},
	}
	si := &vyftv1alpha1.ServiceInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-api", Namespace: "demo-production"},
		Spec:       vyftv1alpha1.ServiceInstanceSpec{Service: "demo-api", Release: vyftv1alpha1.Release{Type: vyftv1alpha1.ReleaseTrack}},
		Status:     vyftv1alpha1.ServiceInstanceStatus{Phase: vyftv1alpha1.PhaseRunning, ReadyReplicas: 2},
	}
	mux, _, _ := newTestServer(t, proj, env, si)

	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/sse/projects/demo/environments/demo-production/status", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("sse request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sse status = %d", resp.StatusCode)
	}

	sc := bufio.NewScanner(resp.Body)
	if !sc.Scan() {
		t.Fatalf("expected initial SSE frame")
	}
	line := sc.Text()
	if !strings.HasPrefix(line, "data: ") {
		t.Fatalf("expected data frame, got %q", line)
	}
	var snapshot map[string]vyftv1alpha1.ServiceInstanceStatus
	if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &snapshot); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if snapshot["demo-api"].Phase != vyftv1alpha1.PhaseRunning || snapshot["demo-api"].ReadyReplicas != 2 {
		t.Fatalf("unexpected status snapshot: %+v", snapshot)
	}
}
