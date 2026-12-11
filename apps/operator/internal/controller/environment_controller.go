package controller

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	v1alpha1 "github.com/zaynharrow/vyft/apps/operator/api/v1alpha1"
)

// EnvironmentReconciler gives each Environment a namespace and a Secret of
// merged Project and Environment variables.
type EnvironmentReconciler struct {
	client.Client
}

// +kubebuilder:rbac:groups=vyft.dev,resources=environments,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=vyft.dev,resources=environments/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=vyft.dev,resources=environments/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch

// Reconcile ensures the Environment's namespace and variables Secret, and
// deletes the namespace when the Environment is deleted.
func (r *EnvironmentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var env v1alpha1.Environment
	if err := r.Get(ctx, req.NamespacedName, &env); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !env.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, r.finalize(ctx, &env)
	}

	status := env.Status.DeepCopy()
	status.ObservedGeneration = env.Generation
	err := r.reconcile(ctx, &env, status)
	return ctrl.Result{}, errors.Join(err, applyStatus(ctx, r, &env, status))
}

func (r *EnvironmentReconciler) reconcile(ctx context.Context, env *v1alpha1.Environment, status *v1alpha1.EnvironmentStatus) error {
	notReady := func(reason, message string) {
		status.Phase = v1alpha1.EnvironmentPending
		setReady(&status.Conditions, env.Generation, metav1.ConditionFalse, reason, message)
	}

	var project v1alpha1.Project
	if err := r.Get(ctx, client.ObjectKey{Name: env.Spec.Project}, &project); err != nil {
		if apierrors.IsNotFound(err) {
			notReady(v1alpha1.ReasonProjectNotFound, fmt.Sprintf("project %q does not exist", env.Spec.Project))
			return nil
		}
		return err
	}
	if err := r.ensureMetadata(ctx, env, &project); err != nil {
		return err
	}

	var ns corev1.Namespace
	err := r.Get(ctx, client.ObjectKey{Name: env.Name}, &ns)
	switch {
	case apierrors.IsNotFound(err):
	case err != nil:
		return err
	case ns.Labels[v1alpha1.LabelEnvironment] != env.Name:
		notReady(v1alpha1.ReasonNamespaceConflict, fmt.Sprintf("namespace %q exists and does not belong to this environment", env.Name))
		return nil
	case !ns.DeletionTimestamp.IsZero():
		notReady(v1alpha1.ReasonNamespaceTerminating, fmt.Sprintf("waiting for the previous namespace %q to finish deleting", env.Name))
		return nil
	}

	owner := ownerRef(env)
	nsApply := corev1ac.Namespace(env.Name).
		WithLabels(managedLabels(env)).
		WithOwnerReferences(owner)
	if err := r.Apply(ctx, nsApply, client.FieldOwner(v1alpha1.FieldManager), client.ForceOwnership); err != nil {
		return fmt.Errorf("apply namespace: %w", err)
	}

	secretApply := corev1ac.Secret(v1alpha1.EnvironmentVariablesSecret, env.Name).
		WithLabels(managedLabels(env)).
		WithOwnerReferences(owner).
		WithType(corev1.SecretTypeOpaque).
		WithData(mergeVariables(project.Spec.Variables, env.Spec.Variables))
	if err := r.Apply(ctx, secretApply, client.FieldOwner(v1alpha1.FieldManager), client.ForceOwnership); err != nil {
		return fmt.Errorf("apply variables secret: %w", err)
	}

	status.Namespace = env.Name
	status.Phase = v1alpha1.EnvironmentActive
	setReady(&status.Conditions, env.Generation, metav1.ConditionTrue, v1alpha1.ReasonReconciled, "")
	return nil
}

// ensureMetadata adds the namespace finalizer and an owner reference to the
// Project, so deleting the Project deletes the Environment.
func (r *EnvironmentReconciler) ensureMetadata(ctx context.Context, env *v1alpha1.Environment, project *v1alpha1.Project) error {
	base := env.DeepCopy()
	controllerutil.AddFinalizer(env, v1alpha1.FinalizerNamespace)
	if err := controllerutil.SetOwnerReference(project, env, r.Scheme()); err != nil {
		return err
	}
	if equality.Semantic.DeepEqual(base.ObjectMeta, env.ObjectMeta) {
		return nil
	}
	return r.Patch(ctx, env, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{}))
}

// finalize deletes the Environment's namespace and removes the finalizer once
// the namespace is gone. Kubernetes only garbage-collects namespaces through
// explicit deletes, so an owner reference alone is not enough.
func (r *EnvironmentReconciler) finalize(ctx context.Context, env *v1alpha1.Environment) error {
	if !controllerutil.ContainsFinalizer(env, v1alpha1.FinalizerNamespace) {
		return nil
	}

	var ns corev1.Namespace
	err := r.Get(ctx, client.ObjectKey{Name: env.Name}, &ns)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	if err == nil && ns.Labels[v1alpha1.LabelEnvironment] == env.Name {
		if ns.DeletionTimestamp.IsZero() {
			if err := r.Delete(ctx, &ns); client.IgnoreNotFound(err) != nil {
				return fmt.Errorf("delete namespace: %w", err)
			}
		}
		// The namespace's delete event requeues this Environment.
		status := env.Status.DeepCopy()
		status.Phase = v1alpha1.EnvironmentTerminating
		setReady(&status.Conditions, env.Generation, metav1.ConditionFalse, v1alpha1.ReasonTerminating,
			fmt.Sprintf("waiting for namespace %q to be deleted", env.Name))
		return applyStatus(ctx, r, env, status)
	}

	base := env.DeepCopy()
	controllerutil.RemoveFinalizer(env, v1alpha1.FinalizerNamespace)
	return r.Patch(ctx, env, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{}))
}

// mergeVariables merges Project variables, then Environment variables, so
// Environment values win.
func mergeVariables(lists ...[]v1alpha1.EnvVar) map[string][]byte {
	data := map[string][]byte{}
	for _, vars := range lists {
		for _, v := range vars {
			if v.Value != nil {
				data[v.Name] = []byte(*v.Value)
			}
		}
	}
	return data
}

func ownerRef(env *v1alpha1.Environment) *metav1ac.OwnerReferenceApplyConfiguration {
	return metav1ac.OwnerReference().
		WithAPIVersion(v1alpha1.GroupVersion.String()).
		WithKind("Environment").
		WithName(env.Name).
		WithUID(env.UID).
		WithController(true).
		WithBlockOwnerDeletion(true)
}

// SetupWithManager registers the reconciler. Project changes requeue all its
// Environments, so variables and ownership stay current.
func (r *EnvironmentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Environment{}).
		Owns(&corev1.Namespace{}).
		Owns(&corev1.Secret{}).
		Watches(&v1alpha1.Project{}, handler.EnqueueRequestsFromMapFunc(
			func(ctx context.Context, obj client.Object) []reconcile.Request {
				envs, err := environmentsOf(ctx, r, obj.GetName())
				if err != nil {
					ctrl.LoggerFrom(ctx).Error(err, "list environments", "project", obj.GetName())
					return nil
				}
				reqs := make([]reconcile.Request, 0, len(envs))
				for _, env := range envs {
					reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKey{Name: env.Name}})
				}
				return reqs
			})).
		Complete(r)
}
