package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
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
	"github.com/zaynharrow/vyft/apps/backend/internal/authz"
	"github.com/zaynharrow/vyft/apps/backend/internal/authz/authztest"
	"github.com/zaynharrow/vyft/apps/backend/internal/kube"
)

var (
	admin = authz.Identity{User: authz.AdminUser, Groups: []string{authz.GroupAdmins, authz.GroupAuthenticated}, Method: "admin"}
	alice = authz.Identity{User: "oidc:alice", Groups: []string{authz.GroupAuthenticated}, Method: "oidc"}

	// adminPolicy is what the vyft-admin ClusterRole bound to vyft:admins
	// allows.
	adminPolicy = authztest.Policy{{Subject: authz.GroupAdmins, Verb: authztest.Any, Group: authztest.Any,
		Resource: authztest.Any, Subresource: authztest.Any, Namespace: authztest.Any}}
)

type testServer struct {
	mux *http.ServeMux
	cl  client.WithWatch
	cs  *k8sfake.Clientset
}

// newTestServer serves the API as id, with RBAC answered from policy.
func newTestServer(t *testing.T, id authz.Identity, policy authztest.Policy, objs ...client.Object) *testServer {
	t.Helper()
	cl := fake.NewClientBuilder().WithScheme(kube.NewScheme()).WithObjects(objs...).
		WithStatusSubresource(&vyftv1alpha1.Project{}, &vyftv1alpha1.Environment{}, &vyftv1alpha1.Service{}, &vyftv1alpha1.ServiceInstance{}).
		Build()
	cs := k8sfake.NewClientset()
	authztest.Install(cs, policy)
	mux := http.NewServeMux()
	as := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authz.WithIdentity(r.Context(), id)))
		})
	}
	api.New(cl, cs, authz.NewSAR(cs, 0), "vyft").Register(mux, as)
	return &testServer{mux: mux, cl: cl, cs: cs}
}

func (s *testServer) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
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
	s.mux.ServeHTTP(rec, req)
	return rec
}

func project(name string) *vyftv1alpha1.Project {
	return &vyftv1alpha1.Project{ObjectMeta: metav1.ObjectMeta{Name: name}}
}

func environment(project, name string) *vyftv1alpha1.Environment {
	return &vyftv1alpha1.Environment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: project}}
}

func namespace(name string, labels map[string]string) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels}}
}

func instance(project, env, service string, status vyftv1alpha1.ServiceInstanceStatus) *vyftv1alpha1.ServiceInstance {
	return &vyftv1alpha1.ServiceInstance{
		ObjectMeta: metav1.ObjectMeta{Name: service, Namespace: vyftv1alpha1.EnvironmentNamespace(project, env)},
		Spec:       vyftv1alpha1.ServiceInstanceSpec{Service: service, Release: vyftv1alpha1.Release{Type: vyftv1alpha1.ReleaseTrack}},
		Status:     status,
	}
}

func service(project, name string) *vyftv1alpha1.Service {
	return &vyftv1alpha1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: project},
		Spec: vyftv1alpha1.ServiceSpec{
			Source: vyftv1alpha1.Source{Type: vyftv1alpha1.SourceGitHub, Config: vyftv1alpha1.SourceConfig{Repo: "acme/api", Image: "ghcr.io/acme/api"}},
			Port:   8080,
		},
	}
}

// Every route must declare what it needs; only the project list may rely on
// filtering instead.
func TestEveryRouteIsAuthorized(t *testing.T) {
	h := api.New(nil, nil, nil, "vyft")
	for _, rt := range api.RouteSummaries(h) {
		if !rt.Authorized && rt.Pattern != "GET /api/projects" {
			t.Errorf("%s has no rules and no project-viewer check", rt.Pattern)
		}
	}
}

// With no permissions, every route refuses and nothing changes.
func TestDeniedRoutesDoNotMutate(t *testing.T) {
	objs := []client.Object{
		project("acme"), environment("acme", "staging"), environment("acme", "production"), service("acme", "api"),
		instance("acme", "staging", "api", vyftv1alpha1.ServiceInstanceStatus{Digest: "sha256:" + strings.Repeat("a", 64)}),
		instance("acme", "production", "api", vyftv1alpha1.ServiceInstanceStatus{}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: "acme-staging"}, Type: corev1.SecretTypeOpaque},
	}
	s := newTestServer(t, alice, nil, objs...)
	before := snapshot(t, s.cl)

	h := api.New(nil, nil, nil, "vyft")
	for _, rt := range api.RouteSummaries(h) {
		method, path, _ := strings.Cut(rt.Pattern, " ")
		path = strings.NewReplacer("{project}", "acme", "{env}", "staging", "{service}", "api", "{name}", "x").Replace(path)
		body := map[string]any{"name": "new", "fromEnvironment": "staging", "data": map[string]string{"k": "v"},
			"server": "s", "username": "u", "password": "p", "release": map[string]string{"type": "track"}}
		rec := s.do(t, method, path, body)
		if rt.Pattern == "GET /api/projects" {
			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
				t.Errorf("%s = %d %s, want an empty list", rt.Pattern, rec.Code, rec.Body.String())
			}
			continue
		}
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d (%s), want 403 or 404", rt.Pattern, rec.Code, rec.Body.String())
		}
	}
	if after := snapshot(t, s.cl); after != before {
		t.Fatalf("denied requests changed objects:\nbefore %s\nafter  %s", before, after)
	}
}

func snapshot(t *testing.T, cl client.Client) string {
	t.Helper()
	ctx := context.Background()
	var b strings.Builder
	lists := []client.ObjectList{
		&vyftv1alpha1.ProjectList{}, &vyftv1alpha1.EnvironmentList{}, &vyftv1alpha1.ServiceList{},
		&vyftv1alpha1.ServiceInstanceList{}, &corev1.SecretList{},
	}
	for _, l := range lists {
		if err := cl.List(ctx, l); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(l)
		b.Write(data)
	}
	return b.String()
}

func TestProjectsAndEnvironments(t *testing.T) {
	s := newTestServer(t, admin, adminPolicy)

	// The operator creates the project namespace; stand in for it.
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var p vyftv1alpha1.Project
			if s.cl.Get(context.Background(), client.ObjectKey{Name: "acme"}, &p) == nil {
				_ = s.cl.Create(context.Background(), namespace("acme", map[string]string{vyftv1alpha1.LabelProject: "acme"}))
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()

	rec := s.do(t, http.MethodPost, "/api/projects", map[string]any{"name": "Acme", "displayName": "Acme Inc"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project = %d %s", rec.Code, rec.Body.String())
	}
	var prod vyftv1alpha1.Environment
	if err := s.cl.Get(context.Background(), client.ObjectKey{Namespace: "acme", Name: "production"}, &prod); err != nil {
		t.Fatalf("default environment: %v", err)
	}

	rec = s.do(t, http.MethodPost, "/api/projects/acme/environments", map[string]any{"name": "Staging"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create environment = %d %s", rec.Code, rec.Body.String())
	}
	var envs []api.EnvironmentResponse
	rec = s.do(t, http.MethodGet, "/api/projects/acme/environments", nil)
	_ = json.NewDecoder(rec.Body).Decode(&envs)
	if len(envs) != 2 || envs[0].Name != "production" || envs[1].Name != "staging" {
		t.Fatalf("environments = %+v", envs)
	}

	rec = s.do(t, http.MethodPatch, "/api/projects/acme", map[string]any{
		"variables": []map[string]string{{"name": "LOG_LEVEL", "value": "debug"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch project = %d %s", rec.Code, rec.Body.String())
	}

	rec = s.do(t, http.MethodDelete, "/api/projects/acme", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete project = %d %s", rec.Code, rec.Body.String())
	}
}

func TestCreateRefusesExistingNamespaces(t *testing.T) {
	s := newTestServer(t, admin, adminPolicy, namespace("taken", nil), project("acme"),
		namespace("acme", map[string]string{vyftv1alpha1.LabelProject: "acme"}), namespace("acme-qa", nil))

	if rec := s.do(t, http.MethodPost, "/api/projects", map[string]any{"name": "taken"}); rec.Code != http.StatusConflict {
		t.Errorf("project over an existing namespace = %d %s", rec.Code, rec.Body.String())
	}
	if rec := s.do(t, http.MethodPost, "/api/projects/acme/environments", map[string]any{"name": "qa"}); rec.Code != http.StatusConflict {
		t.Errorf("environment over an existing namespace = %d %s", rec.Code, rec.Body.String())
	}
}

func TestProjectVisibility(t *testing.T) {
	objs := []client.Object{
		project("acme"), project("shop"), project("hidden"),
		environment("shop", "staging"), environment("shop", "production"),
	}
	policy := authztest.Policy{
		{Subject: "oidc:alice", Verb: "list", Group: "vyft.dev", Resource: "services", Namespace: "acme"},
		{Subject: "oidc:alice", Verb: "list", Group: "vyft.dev", Resource: "serviceinstances", Namespace: "shop-staging"},
	}
	s := newTestServer(t, alice, policy, objs...)

	var projects []api.ProjectResponse
	rec := s.do(t, http.MethodGet, "/api/projects", nil)
	_ = json.NewDecoder(rec.Body).Decode(&projects)
	var names []string
	for _, p := range projects {
		names = append(names, p.Name)
	}
	if !slices.Equal(names, []string{"acme", "shop"}) {
		t.Fatalf("visible projects = %v", names)
	}

	var envs []api.EnvironmentResponse
	rec = s.do(t, http.MethodGet, "/api/projects/shop/environments", nil)
	_ = json.NewDecoder(rec.Body).Decode(&envs)
	if len(envs) != 1 || envs[0].Name != "staging" {
		t.Fatalf("environment-only access sees %+v", envs)
	}

	if rec := s.do(t, http.MethodGet, "/api/projects/hidden", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("hidden project = %d", rec.Code)
	}
}

func TestServicesAndInstances(t *testing.T) {
	digest := "sha256:" + strings.Repeat("b", 64)
	objs := []client.Object{
		project("demo"), environment("demo", "staging"), environment("demo", "production"),
		instance("demo", "staging", "api", vyftv1alpha1.ServiceInstanceStatus{Digest: digest}),
		instance("demo", "production", "api", vyftv1alpha1.ServiceInstanceStatus{}),
	}
	s := newTestServer(t, admin, adminPolicy, objs...)

	rec := s.do(t, http.MethodPost, "/api/projects/demo/services", map[string]any{
		"name": "API", "port": 8080, "position": map[string]float64{"x": 1, "y": 2},
		"source": map[string]any{"config": map[string]any{"repo": "acme/api", "image": "ghcr.io/acme/api",
			"pullSecret": map[string]string{"name": "ghcr", "scope": "Cluster"}}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create service = %d %s", rec.Code, rec.Body.String())
	}
	var svc vyftv1alpha1.Service
	if err := s.cl.Get(context.Background(), client.ObjectKey{Namespace: "demo", Name: "api"}, &svc); err != nil {
		t.Fatalf("service not created with a short name in the project namespace: %v", err)
	}
	if ps := svc.Spec.Source.Config.PullSecret; ps == nil || ps.Name != "ghcr" || ps.Scope != vyftv1alpha1.RegistryCluster {
		t.Fatalf("pullSecret = %+v", ps)
	}

	rec = s.do(t, http.MethodPost, "/api/projects/demo/environments/staging/instances/api/redeploy", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("redeploy = %d %s", rec.Code, rec.Body.String())
	}
	si := getInstance(t, s.cl, "demo-staging", "api")
	if si.Annotations[vyftv1alpha1.AnnotationResolveRequested] == "" || si.Annotations[vyftv1alpha1.AnnotationLastActor] != authz.AdminUser {
		t.Fatalf("redeploy annotations = %v", si.Annotations)
	}

	rec = s.do(t, http.MethodPost, "/api/projects/demo/environments/production/instances/api/promote", map[string]string{"fromEnvironment": "staging"})
	if rec.Code != http.StatusOK {
		t.Fatalf("promote = %d %s", rec.Code, rec.Body.String())
	}
	prod := getInstance(t, s.cl, "demo-production", "api")
	if prod.Spec.Release.Type != vyftv1alpha1.ReleasePin || prod.Spec.Release.Config.Digest != digest {
		t.Fatalf("promoted release = %+v", prod.Spec.Release)
	}
}

func getInstance(t *testing.T, cl client.Client, ns, name string) *vyftv1alpha1.ServiceInstance {
	t.Helper()
	var si vyftv1alpha1.ServiceInstance
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: name}, &si); err != nil {
		t.Fatal(err)
	}
	return &si
}

// A deployer may deploy, promote and scale, and nothing else.
func TestDeployerPermissions(t *testing.T) {
	digest := "sha256:" + strings.Repeat("c", 64)
	objs := []client.Object{
		project("demo"), environment("demo", "staging"), environment("demo", "production"), service("demo", "api"),
		instance("demo", "staging", "api", vyftv1alpha1.ServiceInstanceStatus{Digest: digest}),
		instance("demo", "production", "api", vyftv1alpha1.ServiceInstanceStatus{}),
	}
	deployer := authztest.Policy{}
	for _, rule := range []authztest.Rule{
		{Verb: "get", Group: "vyft.dev", Resource: "serviceinstances"},
		{Verb: "list", Group: "vyft.dev", Resource: "serviceinstances"},
		{Verb: "list", Group: "vyft.dev", Resource: "services"},
		{Verb: "update", Group: "vyft.dev", Resource: "serviceinstances", Subresource: "deploy"},
		{Verb: "update", Group: "vyft.dev", Resource: "serviceinstances", Subresource: "scale"},
	} {
		rule.Subject = "oidc:alice"
		rule.Namespace = authztest.Any
		deployer = append(deployer, rule)
	}
	s := newTestServer(t, alice, deployer, objs...)
	base := "/api/projects/demo/environments/production/instances/api"

	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   any
		want   int
	}{
		{"redeploy", http.MethodPost, base + "/redeploy", nil, http.StatusOK},
		{"promote", http.MethodPost, base + "/promote", map[string]string{"fromEnvironment": "staging"}, http.StatusOK},
		{"pin a release", http.MethodPatch, base, map[string]any{"release": map[string]string{"type": "track"}}, http.StatusOK},
		{"scale", http.MethodPatch, base, map[string]any{"replicas": 3}, http.StatusOK},
		{"edit env", http.MethodPatch, base, map[string]any{"env": []map[string]string{{"name": "A", "value": "b"}}}, http.StatusForbidden},
		{"edit domains", http.MethodPatch, base, map[string]any{"domains": []string{"a.example.com"}}, http.StatusForbidden},
		{"edit the service", http.MethodPatch, "/api/projects/demo/services/api", map[string]any{"port": 9090}, http.StatusForbidden},
		{"delete the service", http.MethodDelete, "/api/projects/demo/services/api", nil, http.StatusForbidden},
		{"write a secret", http.MethodPut, "/api/projects/demo/environments/production/secrets/s", map[string]any{"data": map[string]string{"k": "v"}}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rec := s.do(t, tc.method, tc.path, tc.body); rec.Code != tc.want {
				t.Fatalf("%s %s = %d %s, want %d", tc.method, tc.path, rec.Code, rec.Body.String(), tc.want)
			}
		})
	}
	if actor := getInstance(t, s.cl, "demo-production", "api").Annotations[vyftv1alpha1.AnnotationLastActor]; actor != "oidc:alice" {
		t.Fatalf("last actor = %q", actor)
	}
}

func TestCapabilities(t *testing.T) {
	policy := authztest.Policy{
		{Subject: "oidc:alice", Verb: "list", Group: "vyft.dev", Resource: "services", Namespace: "demo"},
		{Subject: "oidc:alice", Verb: "update", Group: "vyft.dev", Resource: "serviceinstances", Subresource: "deploy", Namespace: "demo-staging"},
	}
	s := newTestServer(t, alice, policy, project("demo"), environment("demo", "staging"))
	var caps map[string]bool
	rec := s.do(t, http.MethodGet, "/api/projects/demo/capabilities?environment=staging", nil)
	if err := json.NewDecoder(rec.Body).Decode(&caps); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if !caps["instances.deploy"] || caps["instances.update"] || caps["services.create"] || caps["project.delete"] {
		t.Fatalf("capabilities = %v", caps)
	}
}

func TestRegistries(t *testing.T) {
	shared := func(name, projects string) *corev1.Secret {
		s := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "vyft"},
			Type:       corev1.SecretTypeDockerConfigJson,
			Data:       map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{"ghcr.io":{"username":"u","password":"p"}}}`)},
		}
		if projects != "" {
			s.Annotations = map[string]string{vyftv1alpha1.AnnotationAllowedProjects: projects}
		}
		return s
	}
	s := newTestServer(t, admin, adminPolicy, project("demo"), shared("everyone", ""), shared("only-demo", "demo"), shared("only-shop", "shop"))

	rec := s.do(t, http.MethodPost, "/api/registries", map[string]any{
		"name": "ghcr-pull", "server": "ghcr.io", "username": "octocat", "password": "super-secret-token", "projects": []string{"demo"},
	})
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "super-secret-token") {
		t.Fatalf("create shared registry = %d %s", rec.Code, rec.Body.String())
	}
	rec = s.do(t, http.MethodGet, "/api/registries", nil)
	if strings.Contains(rec.Body.String(), "super-secret-token") || !strings.Contains(rec.Body.String(), `"projects":["demo"]`) {
		t.Fatalf("list shared registries = %s", rec.Body.String())
	}

	rec = s.do(t, http.MethodPost, "/api/projects/demo/registries", map[string]any{
		"name": "own", "server": "registry.example.com", "username": "u", "password": "pw",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project registry = %d %s", rec.Code, rec.Body.String())
	}

	var available []api.AvailableRegistry
	rec = s.do(t, http.MethodGet, "/api/projects/demo/registries/available", nil)
	_ = json.NewDecoder(rec.Body).Decode(&available)
	var got []string
	for _, a := range available {
		got = append(got, fmt.Sprintf("%s/%s", a.Scope, a.Name))
	}
	want := []string{"Project/own", "Cluster/everyone", "Cluster/ghcr-pull", "Cluster/only-demo"}
	if !slices.Equal(got, want) {
		t.Fatalf("available registries = %v, want %v", got, want)
	}
}

func TestEnvSecretsMaskValuesAndProtectOperatorSecrets(t *testing.T) {
	opSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vyftv1alpha1.EnvironmentVariablesSecret,
			Namespace: "demo-production",
			Labels:    map[string]string{vyftv1alpha1.LabelManagedBy: vyftv1alpha1.ManagedByValue},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{"FOO": []byte("bar")},
	}
	s := newTestServer(t, admin, adminPolicy, project("demo"), environment("demo", "production"), opSecret)
	base := "/api/projects/demo/environments/production/secrets"

	rec := s.do(t, http.MethodPut, base+"/app-secrets", map[string]any{"data": map[string]string{"API_KEY": "shhh-very-secret"}})
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "shhh-very-secret") {
		t.Fatalf("upsert secret = %d %s", rec.Code, rec.Body.String())
	}
	var secrets []api.EnvSecretResponse
	rec = s.do(t, http.MethodGet, base, nil)
	_ = json.NewDecoder(rec.Body).Decode(&secrets)
	if len(secrets) != 1 || secrets[0].Name != "app-secrets" || !slices.Equal(secrets[0].Keys, []string{"API_KEY"}) {
		t.Fatalf("secrets = %+v", secrets)
	}
	if rec := s.do(t, http.MethodDelete, base+"/"+vyftv1alpha1.EnvironmentVariablesSecret, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("delete operator secret = %d", rec.Code)
	}
}

func TestStatusSSEInitialSnapshot(t *testing.T) {
	objs := []client.Object{
		project("demo"), environment("demo", "production"),
		instance("demo", "production", "api", vyftv1alpha1.ServiceInstanceStatus{Phase: vyftv1alpha1.PhaseRunning, ReadyReplicas: 2}),
	}
	s := newTestServer(t, admin, adminPolicy, objs...)
	srv := httptest.NewServer(s.mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/sse/projects/demo/environments/production/status", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("sse request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sse status = %d", resp.StatusCode)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	payload, ok := strings.CutPrefix(strings.TrimSpace(line), "data: ")
	if !ok {
		t.Fatalf("first line = %q", line)
	}
	var statuses map[string]vyftv1alpha1.ServiceInstanceStatus
	if err := json.Unmarshal([]byte(payload), &statuses); err != nil {
		t.Fatal(err)
	}
	if statuses["api"].Phase != vyftv1alpha1.PhaseRunning || statuses["api"].ReadyReplicas != 2 {
		t.Fatalf("statuses = %+v", statuses)
	}
}
