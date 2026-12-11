package controller

import (
	"context"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	v1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"
)

// ProjectReconciler reports a Project's Environments in its status.
type ProjectReconciler struct {
	client.Client
}

// +kubebuilder:rbac:groups=vyft.dev,resources=projects,verbs=get;list;watch
// +kubebuilder:rbac:groups=vyft.dev,resources=projects/status,verbs=get;update;patch

// Reconcile lists the Project's Environments into status.environments.
func (r *ProjectReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var project v1alpha1.Project
	if err := r.Get(ctx, req.NamespacedName, &project); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !project.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	envs, err := environmentsOf(ctx, r, project.Name)
	if err != nil {
		return ctrl.Result{}, err
	}
	names := make([]string, 0, len(envs))
	for _, env := range envs {
		names = append(names, env.Name)
	}
	slices.Sort(names)

	status := project.Status.DeepCopy()
	status.Environments = names
	status.ObservedGeneration = project.Generation
	setReady(&status.Conditions, project.Generation, metav1.ConditionTrue, v1alpha1.ReasonReconciled, "")
	return ctrl.Result{}, applyStatus(ctx, r, &project, status)
}

// SetupWithManager registers the reconciler. Environment changes requeue
// their Project.
func (r *ProjectReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Project{}).
		Watches(&v1alpha1.Environment{}, handler.EnqueueRequestsFromMapFunc(
			func(_ context.Context, obj client.Object) []reconcile.Request {
				env, ok := obj.(*v1alpha1.Environment)
				if !ok {
					return nil
				}
				return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: env.Spec.Project}}}
			})).
		Complete(r)
}
