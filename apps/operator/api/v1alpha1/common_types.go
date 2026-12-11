package v1alpha1

import (
	"k8s.io/apimachinery/pkg/api/resource"
)

// Labels, annotations and finalizers set by the operator.
const (
	LabelProject     = "vyft.dev/project"
	LabelEnvironment = "vyft.dev/environment"
	LabelService     = "vyft.dev/service"

	// LabelManagedBy marks every object the operator creates.
	LabelManagedBy = "app.kubernetes.io/managed-by"
	ManagedByValue = "vyft-operator"

	// EnvironmentVariablesSecret holds the merged Project and Environment
	// variables in each Environment's namespace.
	EnvironmentVariablesSecret = "vyft-environment-variables"

	// AnnotationResolveRequested is set on a ServiceInstance by the webhook
	// receiver to the GitHub delivery ID that asked for the tracked tag to be
	// resolved again. The controller resolves when it differs from
	// status.lastResolvedRequest.
	AnnotationResolveRequested = "vyft.dev/resolve-requested"

	// FinalizerNamespace deletes an Environment's namespace when the
	// Environment is deleted.
	FinalizerNamespace = "vyft.dev/namespace"

	// FieldManager is the server-side apply field manager.
	FieldManager = "vyft-operator"
)

// Condition types.
const (
	ConditionReady       = "Ready"
	ConditionSourceReady = "SourceReady"
	ConditionAvailable   = "Available"
)

// Condition reasons.
const (
	ReasonReconciled           = "Reconciled"
	ReasonTerminating          = "Terminating"
	ReasonProjectNotFound      = "ProjectNotFound"
	ReasonNamespaceConflict    = "NamespaceConflict"
	ReasonNamespaceTerminating = "NamespaceTerminating"
	ReasonDependencyNotReady   = "DependencyNotReady"
	ReasonServiceNotFound      = "ServiceNotFound"
	ReasonEnvironmentNotFound  = "EnvironmentNotFound"
	ReasonProjectMismatch      = "ProjectMismatch"
	ReasonResolved             = "Resolved"
	ReasonResolveFailed        = "ResolveFailed"
	ReasonPullSecretNotFound   = "PullSecretNotFound"
	ReasonDeploying            = "Deploying"
	ReasonAvailable            = "Available"
	ReasonRolloutFailed        = "RolloutFailed"
	ReasonGatewayNotConfigured = "GatewayNotConfigured"
	ReasonGatewayNotFound      = "GatewayNotFound"
	ReasonRouteNotAccepted     = "RouteNotAccepted"
)

// EnvVar is an environment variable: a name plus exactly one of value or
// valueFrom.
// +kubebuilder:validation:XValidation:rule="has(self.value) != has(self.valueFrom)",message="exactly one of value or valueFrom must be set"
type EnvVar struct {
	// Name of the variable.
	// +required
	// +kubebuilder:validation:MaxLength=256
	// +kubebuilder:validation:Pattern=`^[A-Za-z_][A-Za-z0-9_]*$`
	Name string `json:"name"`

	// Value is a plain value.
	// +optional
	// +kubebuilder:validation:MaxLength=32768
	Value *string `json:"value,omitempty"`

	// ValueFrom reads the value from another Service or a Secret.
	// +optional
	ValueFrom *EnvVarSource `json:"valueFrom,omitempty"`
}

// EnvVarSource holds exactly one of serviceRef or secretRef.
// +kubebuilder:validation:XValidation:rule="has(self.serviceRef) != has(self.secretRef)",message="exactly one of serviceRef or secretRef must be set"
type EnvVarSource struct {
	// ServiceRef reads an output of another Service's instance in the same
	// Environment.
	// +optional
	ServiceRef *ServiceRef `json:"serviceRef,omitempty"`

	// SecretRef reads a key of a Secret in the Environment's namespace.
	// +optional
	SecretRef *SecretKeyRef `json:"secretRef,omitempty"`
}

// ServiceOutput names a value a ServiceInstance publishes in status.outputs.
// +kubebuilder:validation:Enum=host;port;internalUrl;url
type ServiceOutput string

// Service outputs.
const (
	OutputHost        ServiceOutput = "host"
	OutputPort        ServiceOutput = "port"
	OutputInternalURL ServiceOutput = "internalUrl"
	OutputURL         ServiceOutput = "url"
)

// ServiceRef points at another Service of the same Project.
type ServiceRef struct {
	// Name of the Service.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	Name string `json:"name"`

	// Output to read.
	// +required
	Output ServiceOutput `json:"output"`
}

// SecretKeyRef points at one key of a Secret.
type SecretKeyRef struct {
	// Name of the Secret.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	Name string `json:"name"`

	// Key within the Secret.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	Key string `json:"key"`
}

// Resources sets the CPU and memory of each replica. Both are applied as
// requests and limits.
type Resources struct {
	// CPU per replica, e.g. 250m.
	// +optional
	CPU *resource.Quantity `json:"cpu,omitempty"`

	// Memory per replica, e.g. 256Mi.
	// +optional
	Memory *resource.Quantity `json:"memory,omitempty"`
}
