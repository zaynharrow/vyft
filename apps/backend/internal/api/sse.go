package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"sigs.k8s.io/controller-runtime/pkg/client"

	vyftv1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"

	"github.com/zaynharrow/vyft/apps/backend/internal/k8sevents"
	"github.com/zaynharrow/vyft/apps/backend/internal/platform/apierr"
	"github.com/zaynharrow/vyft/apps/backend/internal/platform/httpx"
)

const (
	sseDebounce  = 200 * time.Millisecond
	sseHeartbeat = 25 * time.Second
)

// streamEnvStatus watches ServiceInstances in an Environment namespace and
// pushes full status maps (keyed by service name) over SSE.
func (h *Handler) streamEnvStatus(w http.ResponseWriter, r *http.Request) {
	if h.k8s == nil {
		httpx.WriteError(w, r, apierr.ServiceUnavailable("kubernetes client unavailable"))
		return
	}
	project, err := httpx.PathString(r, "project")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if _, err := h.requireEnvironment(r.Context(), project, envName); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var list vyftv1alpha1.ServiceInstanceList
	if err := h.k8s.List(r.Context(), &list, client.InNamespace(envName)); err != nil {
		httpx.WriteError(w, r, apierr.FromKube(err))
		return
	}
	statuses := make(map[string]vyftv1alpha1.ServiceInstanceStatus, len(list.Items))
	for i := range list.Items {
		si := &list.Items[i]
		statuses[si.Name] = si.Status
	}

	watcher, err := h.k8s.Watch(r.Context(), &vyftv1alpha1.ServiceInstanceList{}, client.InNamespace(envName), &client.ListOptions{
		Raw: &metav1.ListOptions{ResourceVersion: list.ResourceVersion},
	})
	if err != nil {
		httpx.WriteError(w, r, apierr.ServiceUnavailable(err.Error()))
		return
	}
	defer watcher.Stop()

	rc := initSSE(w)
	send := func() bool {
		payload, err := json.Marshal(statuses)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	if !send() {
		return
	}

	debounce := time.NewTimer(0)
	if !debounce.Stop() {
		<-debounce.C
	}
	defer debounce.Stop()
	heartbeat := time.NewTicker(sseHeartbeat)
	defer heartbeat.Stop()
	pending := false

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-watcher.ResultChan():
			if !ok {
				return
			}
			si, ok := ev.Object.(*vyftv1alpha1.ServiceInstance)
			if !ok {
				continue
			}
			switch ev.Type {
			case watch.Added, watch.Modified:
				statuses[si.Name] = si.Status
			case watch.Deleted:
				delete(statuses, si.Name)
			default:
				continue
			}
			if !pending {
				pending = true
				debounce.Reset(sseDebounce)
			}
		case <-debounce.C:
			pending = false
			if !send() {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		}
	}
}

// streamServiceEvents watches CoreV1 Events in the Environment namespace and
// streams events matching the given ServiceInstance over SSE.
func (h *Handler) streamServiceEvents(w http.ResponseWriter, r *http.Request) {
	if h.k8s == nil || h.cs == nil {
		httpx.WriteError(w, r, apierr.ServiceUnavailable("kubernetes client unavailable"))
		return
	}
	project, err := httpx.PathString(r, "project")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	envName, err := httpx.PathString(r, "env")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	serviceName, err := httpx.PathString(r, "service")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if _, err := h.requireEnvironment(r.Context(), project, envName); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	watcher, err := h.cs.CoreV1().Events(envName).Watch(r.Context(), metav1.ListOptions{})
	if err != nil {
		httpx.WriteError(w, r, apierr.ServiceUnavailable(err.Error()))
		return
	}
	defer watcher.Stop()

	rc := initSSE(w)
	if _, err := fmt.Fprint(w, ": ready\n\n"); err != nil {
		return
	}
	if rc.Flush() != nil {
		return
	}

	heartbeat := time.NewTicker(sseHeartbeat)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-watcher.ResultChan():
			if !ok {
				return
			}
			if ev.Type != watch.Added && ev.Type != watch.Modified {
				continue
			}
			ke, ok := ev.Object.(*corev1.Event)
			if !ok || !k8sevents.Matches(ke, serviceName) {
				continue
			}
			payload, err := json.Marshal(k8sevents.Convert(ke))
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		}
	}
}

func initSSE(w http.ResponseWriter) *http.ResponseController {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	return http.NewResponseController(w)
}
