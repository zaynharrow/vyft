package controller

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	v1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"
)

// CacheOptions limits the Secret cache to Secrets the operator owns. User
// Secrets are read directly when needed.
func CacheOptions() cache.Options {
	return cache.Options{ByObject: map[client.Object]cache.ByObject{
		&corev1.Secret{}: {Label: labels.SelectorFromSet(labels.Set{
			v1alpha1.LabelManagedBy: v1alpha1.ManagedByValue,
		})},
	}}
}

// Options configure the reconcilers.
type Options struct {
	// OperatorNamespace holds the pull and webhook Secrets Services refer to.
	OperatorNamespace string
	// Gateway is the Gateway API Gateway that instance domains attach to.
	Gateway Gateway
}

// Gateway identifies a Gateway, and optionally one of its listeners.
type Gateway struct {
	Namespace string
	Name      string
	// Listener is the listener (sectionName) routes attach to; empty
	// attaches to every listener that accepts them.
	Listener string
}

// ParseGateway parses "namespace/name" or "namespace/name/listener".
func ParseGateway(s string) (Gateway, error) {
	if s == "" {
		return Gateway{}, nil
	}
	parts := strings.Split(s, "/")
	if len(parts) < 2 || len(parts) > 3 || parts[0] == "" || parts[1] == "" {
		return Gateway{}, fmt.Errorf("gateway %q must be namespace/name or namespace/name/listener", s)
	}
	g := Gateway{Namespace: parts[0], Name: parts[1]}
	if len(parts) == 3 {
		g.Listener = parts[2]
	}
	return g, nil
}

func (g Gateway) String() string {
	return g.Namespace + "/" + g.Name
}

// Setup registers the field indexes and every reconciler with mgr.
func Setup(ctx context.Context, mgr ctrl.Manager, opts Options, resolver DigestResolver) error {
	if err := SetupIndexes(ctx, mgr); err != nil {
		return fmt.Errorf("indexes: %w", err)
	}
	if err := (&ProjectReconciler{Client: mgr.GetClient()}).SetupWithManager(mgr); err != nil {
		return fmt.Errorf("project controller: %w", err)
	}
	if err := (&EnvironmentReconciler{Client: mgr.GetClient()}).SetupWithManager(mgr); err != nil {
		return fmt.Errorf("environment controller: %w", err)
	}
	if err := (&ServiceReconciler{Client: mgr.GetClient()}).SetupWithManager(mgr); err != nil {
		return fmt.Errorf("service controller: %w", err)
	}
	// HTTPRoutes are only used when the Gateway API CRDs are installed.
	_, err := mgr.GetRESTMapper().RESTMapping(
		schema.GroupKind{Group: gatewayv1.GroupName, Kind: "HTTPRoute"}, gatewayv1.GroupVersion.Version)
	if err != nil && !meta.IsNoMatchError(err) {
		return fmt.Errorf("discover gateway api: %w", err)
	}
	instances := &ServiceInstanceReconciler{
		Client:     mgr.GetClient(),
		APIReader:  mgr.GetAPIReader(),
		Resolver:   resolver,
		Options:    opts,
		gatewayAPI: err == nil,
	}
	if err := instances.SetupWithManager(mgr); err != nil {
		return fmt.Errorf("service instance controller: %w", err)
	}
	return nil
}
