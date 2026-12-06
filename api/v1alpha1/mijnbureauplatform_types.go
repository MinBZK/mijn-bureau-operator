// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// MijnBureauPlatformSpec defines the shared platform services.
type MijnBureauPlatformSpec struct {
	// Identity configures the shared Keycloak instance.
	// +optional
	Identity IdentitySpec `json:"identity,omitempty"`

	// SharedServices configures platform-wide Collabora, ClamAV and LiveKit.
	// +optional
	SharedServices SharedServicesSpec `json:"sharedServices,omitempty"`
}

// MijnBureauPlatformStatus defines the observed state of the platform.
type MijnBureauPlatformStatus struct {
	// Phase is Provisioning, Ready, Degraded or Deleting.
	// +optional
	Phase string `json:"phase,omitempty"`

	// ObservedGeneration is the generation last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions represent the current state of the platform.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=mbp,categories=mijnbureau
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// MijnBureauPlatform provides shared services to tenants.
type MijnBureauPlatform struct {
	metav1.TypeMeta `json:",inline"`

	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// +required
	Spec MijnBureauPlatformSpec `json:"spec"`

	// +optional
	Status MijnBureauPlatformStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// MijnBureauPlatformList contains a list of MijnBureauPlatform resources.
type MijnBureauPlatformList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []MijnBureauPlatform `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &MijnBureauPlatform{}, &MijnBureauPlatformList{})
		return nil
	})
}
