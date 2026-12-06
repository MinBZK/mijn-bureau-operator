// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// MijnBureauSpec defines one tenant.
type MijnBureauSpec struct {
	// DisplayName is the human-readable tenant name.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=64
	// +optional
	DisplayName string `json:"displayName,omitempty"`

	// Domain is the tenant base domain, for example acme.example.nl.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	Domain string `json:"domain"`

	// PlatformRef points at the MijnBureauPlatform that provides shared services.
	// +kubebuilder:default=default
	// +optional
	PlatformRef string `json:"platformRef,omitempty"`

	// Apps selects the app preset and per-app overrides.
	// +optional
	Apps AppsSpec `json:"apps,omitempty"`

	// DeletionPolicy controls what happens to tenant data when the resource is deleted.
	// +kubebuilder:validation:Enum=Retain;Delete
	// +kubebuilder:default=Retain
	// +optional
	DeletionPolicy string `json:"deletionPolicy,omitempty"`

	// Services configures Collabora, ClamAV and LiveKit placement.
	// +optional
	Services ServicesSpec `json:"services,omitempty"`

	// Networking configures tenant network policy.
	// +optional
	Networking NetworkingSpec `json:"networking,omitempty"`

	// Resources selects the per-namespace resource profile.
	// +optional
	Resources ResourceSpec `json:"resources,omitempty"`

	// RBAC configures tenant-scoped access.
	// +optional
	RBAC RBACSpec `json:"rbac,omitempty"`

	// Secrets controls how tenant secrets are produced.
	// +optional
	Secrets SecretsSpec `json:"secrets,omitempty"`
}

// MijnBureauStatus defines the observed state of a tenant.
type MijnBureauStatus struct {
	// Phase is Provisioning, Ready, Degraded or Deleting.
	// +optional
	Phase string `json:"phase,omitempty"`

	// ObservedGeneration is the generation last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Namespaces lists the namespaces owned by this tenant.
	// +optional
	Namespaces []string `json:"namespaces,omitempty"`

	// Endpoints maps an app or service name to its URL.
	// +optional
	Endpoints map[string]string `json:"endpoints,omitempty"`

	// Conditions represent the current state of the tenant.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=mb,categories=mijnbureau
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Domain",type=string,JSONPath=`.spec.domain`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// MijnBureau is a multi-tenant MijnBureau installation.
type MijnBureau struct {
	metav1.TypeMeta `json:",inline"`

	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// +required
	Spec MijnBureauSpec `json:"spec"`

	// +optional
	Status MijnBureauStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// MijnBureauList contains a list of MijnBureau resources.
type MijnBureauList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []MijnBureau `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &MijnBureau{}, &MijnBureauList{})
		return nil
	})
}
