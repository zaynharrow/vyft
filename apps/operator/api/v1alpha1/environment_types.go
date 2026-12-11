package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EnvironmentSpec is the desired state of an Environment.
type EnvironmentSpec struct {
	// Project is the name of the owning Project.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=61
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="project is immutable"
	Project string `json:"project"`

	// DisplayName is the label shown in the UI. Defaults to metadata.name.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	DisplayName string `json:"displayName,omitempty"`

	// Variables are injected into every Service in this Environment and
	// override Project variables with the same name. Only plain values are
	// supported.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=256
	// +kubebuilder:validation:XValidation:rule="self.all(v, has(v.value))",message="environment variables support only value; use valueFrom in Service or ServiceInstance env"
	Variables []EnvVar `json:"variables,omitempty"`
}

// EnvironmentPhase summarises the state of an Environment.
// +kubebuilder:validation:Enum=Pending;Active;Terminating
type EnvironmentPhase string

// Environment phases.
const (
	EnvironmentPending     EnvironmentPhase = "Pending"
	EnvironmentActive      EnvironmentPhase = "Active"
	EnvironmentTerminating EnvironmentPhase = "Terminating"
)

// EnvironmentStatus is the observed state of an Environment.
type EnvironmentStatus struct {
	// Namespace holding this Environment's ServiceInstances.
	// +optional
	Namespace string `json:"namespace,omitempty"`

	// Phase is Pending until the namespace exists, Active after, and
	// Terminating while the namespace is deleted.
	// +optional
	Phase EnvironmentPhase `json:"phase,omitempty"`

	// Conditions: Ready, true once the namespace and variables Secret are in
	// place; reasons ProjectNotFound, NamespaceConflict, NamespaceTerminating,
	// Terminating.
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the metadata.generation the status was written for.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// Environment is one copy of a Project, such as staging or production. Each
// Environment gets a namespace with the same name.
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,categories=vyft
// +kubebuilder:printcolumn:name="Project",type=string,JSONPath=`.spec.project`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.matches('^[a-z]([-a-z0-9]*[a-z0-9])?$')",message="name must be lowercase letters, digits and '-', start with a letter and end with a letter or digit"
// +kubebuilder:validation:XValidation:rule="self.metadata.name.startsWith(self.spec.project + '-')",message="name must start with the project name followed by '-'"
// +kubebuilder:validation:XValidation:rule="size(self.metadata.name) <= 63",message="name must be at most 63 characters"
type Environment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec EnvironmentSpec `json:"spec"`

	// +optional
	Status EnvironmentStatus `json:"status,omitempty"`
}

// EnvironmentList contains a list of Environment.
// +kubebuilder:object:root=true
type EnvironmentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Environment `json:"items"`
}

func init() {
	register(&Environment{}, &EnvironmentList{})
}
