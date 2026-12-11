package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	v1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"
)

// ServiceReconciler gives a Service one ServiceInstance in every Environment
// of its Project.
type ServiceReconciler struct {
	client.Client
}

// +kubebuilder:rbac:groups=vyft.dev,resources=services,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=vyft.dev,resources=services/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=vyft.dev,resources=serviceinstances,verbs=get;list;watch;create

// Reconcile creates missing ServiceInstances and reports where the Service
// runs. It never changes an existing instance.
func (r *ServiceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var svc v1alpha1.Service
	if err := r.Get(ctx, req.NamespacedName, &svc); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !svc.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	status := svc.Status.DeepCopy()
	status.ObservedGeneration = svc.Generation
	err := r.reconcile(ctx, &svc, status)
	return ctrl.Result{}, errors.Join(err, applyStatus(ctx, r, &svc, status))
}

func (r *ServiceReconciler) reconcile(ctx context.Context, svc *v1alpha1.Service, status *v1alpha1.ServiceStatus) error {
	var project v1alpha1.Project
	if err := r.Get(ctx, client.ObjectKey{Name: svc.Spec.Project}, &project); err != nil {
		if apierrors.IsNotFound(err) {
			setReady(&status.Conditions, svc.Generation, metav1.ConditionFalse, v1alpha1.ReasonProjectNotFound,
				fmt.Sprintf("project %q does not exist", svc.Spec.Project))
			return nil
		}
		return err
	}

	// Owner reference to the Project, so deleting the Project deletes the
	// Service and, through it, its instances.
	base := svc.DeepCopy()
	if err := controllerutil.SetOwnerReference(&project, svc, r.Scheme()); err != nil {
		return err
	}
	if !equality.Semantic.DeepEqual(base.OwnerReferences, svc.OwnerReferences) {
		if err := r.Patch(ctx, svc, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{})); err != nil {
			return err
		}
	}

	envs, err := environmentsOf(ctx, r, svc.Spec.Project)
	if err != nil {
		return err
	}
	for _, env := range envs {
		// The namespace exists once the Environment is Active.
		if env.Status.Phase != v1alpha1.EnvironmentActive || !env.DeletionTimestamp.IsZero() {
			continue
		}
		if err := r.ensureInstance(ctx, svc, env.Name); err != nil {
			return err
		}
	}

	instances, err := instancesOf(ctx, r, svc.Name)
	if err != nil {
		return err
	}
	namespaces := make([]string, 0, len(instances))
	for _, si := range instances {
		namespaces = append(namespaces, si.Namespace)
	}
	slices.Sort(namespaces)
	status.Instances = namespaces
	setReady(&status.Conditions, svc.Generation, metav1.ConditionTrue, v1alpha1.ReasonReconciled, "")
	return nil
}

// ensureInstance creates the Service's instance in namespace if it is
// missing. New instances track the Service's tag.
func (r *ServiceReconciler) ensureInstance(ctx context.Context, svc *v1alpha1.Service, namespace string) error {
	si := &v1alpha1.ServiceInstance{
		ObjectMeta: metav1.ObjectMeta{Name: svc.Name, Namespace: namespace},
		Spec: v1alpha1.ServiceInstanceSpec{
			Service: svc.Name,
			Release: v1alpha1.Release{Type: v1alpha1.ReleaseTrack},
		},
	}
	if err := controllerutil.SetControllerReference(svc, si, r.Scheme()); err != nil {
		return err
	}
	if err := r.Create(ctx, si); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create instance in %s: %w", namespace, err)
	}
	return nil
}

// SetupWithManager registers the reconciler. New or changed Environments
// requeue their project's Services; instance changes requeue their Service.
func (r *ServiceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Service{}).
		Watches(&v1alpha1.Environment{}, handler.EnqueueRequestsFromMapFunc(
			func(ctx context.Context, obj client.Object) []reconcile.Request {
				env, ok := obj.(*v1alpha1.Environment)
				if !ok {
					return nil
				}
				svcs, err := servicesOf(ctx, r, env.Spec.Project)
				if err != nil {
					ctrl.LoggerFrom(ctx).Error(err, "list services", "project", env.Spec.Project)
					return nil
				}
				reqs := make([]reconcile.Request, 0, len(svcs))
				for _, svc := range svcs {
					reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKey{Name: svc.Name}})
				}
				return reqs
			})).
		Watches(&v1alpha1.ServiceInstance{}, handler.EnqueueRequestsFromMapFunc(
			func(_ context.Context, obj client.Object) []reconcile.Request {
				si, ok := obj.(*v1alpha1.ServiceInstance)
				if !ok {
					return nil
				}
				return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: si.Spec.Service}}}
			})).
		Complete(r)
}
