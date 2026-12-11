package controller

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	v1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"
)

// Field indexes the reconcilers list by.
const (
	// indexProject indexes Environments and Services by spec.project.
	indexProject = "spec.project"
	// indexService indexes ServiceInstances by spec.service.
	indexService = "spec.service"
)

// SetupIndexes registers the field indexes.
func SetupIndexes(ctx context.Context, mgr manager.Manager) error {
	indexer := mgr.GetFieldIndexer()
	if err := indexer.IndexField(ctx, &v1alpha1.Environment{}, indexProject, func(obj client.Object) []string {
		if env, ok := obj.(*v1alpha1.Environment); ok {
			return []string{env.Spec.Project}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := indexer.IndexField(ctx, &v1alpha1.Service{}, indexProject, func(obj client.Object) []string {
		if svc, ok := obj.(*v1alpha1.Service); ok {
			return []string{svc.Spec.Project}
		}
		return nil
	}); err != nil {
		return err
	}
	return indexer.IndexField(ctx, &v1alpha1.ServiceInstance{}, indexService, func(obj client.Object) []string {
		if si, ok := obj.(*v1alpha1.ServiceInstance); ok {
			return []string{si.Spec.Service}
		}
		return nil
	})
}

// environmentsOf lists the Environments of a project.
func environmentsOf(ctx context.Context, c client.Reader, project string) ([]v1alpha1.Environment, error) {
	var list v1alpha1.EnvironmentList
	if err := c.List(ctx, &list, client.MatchingFields{indexProject: project}); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// servicesOf lists the Services of a project.
func servicesOf(ctx context.Context, c client.Reader, project string) ([]v1alpha1.Service, error) {
	var list v1alpha1.ServiceList
	if err := c.List(ctx, &list, client.MatchingFields{indexProject: project}); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// instancesOf lists the ServiceInstances of a Service in every namespace.
func instancesOf(ctx context.Context, c client.Reader, service string) ([]v1alpha1.ServiceInstance, error) {
	var list v1alpha1.ServiceInstanceList
	if err := c.List(ctx, &list, client.MatchingFields{indexService: service}); err != nil {
		return nil, err
	}
	return list.Items, nil
}
