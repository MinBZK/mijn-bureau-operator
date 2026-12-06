// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package v1alpha1

// ServiceMode controls where a supporting service runs.
// +kubebuilder:validation:Enum=dedicated;shared;external
type ServiceMode string

const (
	// ServiceModeDedicated runs the service inside the tenant.
	ServiceModeDedicated ServiceMode = "dedicated"
	// ServiceModeShared uses the platform-wide shared instance.
	ServiceModeShared ServiceMode = "shared"
	// ServiceModeExternal uses an endpoint managed outside the operator.
	ServiceModeExternal ServiceMode = "external"
)

// RecordingMode controls where LiveKit recordings are written.
// +kubebuilder:validation:Enum=tenantEgress;sharedEgress;sharedBucket;disabled
type RecordingMode string

const (
	// RecordingModeTenantEgress runs a tenant-scoped Egress deployment.
	// This is only safe when the LiveKit server is dedicated.
	RecordingModeTenantEgress RecordingMode = "tenantEgress"
	// RecordingModeSharedEgress uses the platform Egress pool and passes the
	// tenant's S3 output in each request.
	RecordingModeSharedEgress RecordingMode = "sharedEgress"
	// RecordingModeSharedBucket writes to a shared bucket under a tenant prefix.
	RecordingModeSharedBucket RecordingMode = "sharedBucket"
	// RecordingModeDisabled disables recordings.
	RecordingModeDisabled RecordingMode = "disabled"
)

// SecretReference points at a Secret in a namespace.
type SecretReference struct {
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// +kubebuilder:validation:MinLength=1
	Namespace string `json:"namespace"`
}

// ServiceSpec configures a supporting service.
// +kubebuilder:validation:XValidation:rule="self.mode != 'external' || (has(self.endpoint) && self.endpoint.size() > 0)",message="endpoint is required when mode is external"
type ServiceSpec struct {
	// Mode is dedicated, shared, or external.
	// +kubebuilder:default=dedicated
	// +optional
	Mode ServiceMode `json:"mode,omitempty"`

	// Endpoint is the service URL or host:port used in external mode.
	// +optional
	Endpoint string `json:"endpoint,omitempty"`

	// CredentialsSecretRef points at credentials for external mode.
	// +optional
	CredentialsSecretRef *SecretReference `json:"credentialsSecretRef,omitempty"`
}

// RecordingSpec configures LiveKit recording output.
type RecordingSpec struct {
	// +kubebuilder:default=tenantEgress
	// +optional
	Mode RecordingMode `json:"mode,omitempty"`
}

// LiveKitServiceSpec configures LiveKit for a tenant.
// +kubebuilder:validation:XValidation:rule="!(self.mode == 'shared' && self.recording.mode == 'tenantEgress')",message="livekit.recording.mode tenantEgress requires livekit.mode dedicated"
type LiveKitServiceSpec struct {
	ServiceSpec `json:",inline"`

	// Recording configures how recordings are written.
	// +optional
	Recording RecordingSpec `json:"recording,omitempty"`
}

// ServicesSpec configures the supporting services shared by several apps.
type ServicesSpec struct {
	// +optional
	Collabora ServiceSpec `json:"collabora,omitempty"`

	// +optional
	ClamAV ServiceSpec `json:"clamav,omitempty"`

	// +optional
	LiveKit LiveKitServiceSpec `json:"livekit,omitempty"`
}

// AppOverride enables or disables a single app from the preset.
type AppOverride struct {
	// +optional
	Enabled *bool `json:"enabled,omitempty"`
}

// AppsSpec selects the app preset and applies per-app overrides.
type AppsSpec struct {
	// Preset selects the initial app set.
	// +kubebuilder:validation:Enum=full;collaboration;minimal
	// +kubebuilder:default=full
	// +optional
	Preset string `json:"preset,omitempty"`

	// Overrides enables or disables individual apps.
	// +optional
	Overrides map[string]AppOverride `json:"overrides,omitempty"`
}

// ResourceSpec selects the per-namespace resource profile.
type ResourceSpec struct {
	// +kubebuilder:validation:Enum=small;medium;large
	// +kubebuilder:default=medium
	// +optional
	Profile string `json:"profile,omitempty"`
}

// RBACSpec configures tenant-scoped RBAC.
type RBACSpec struct {
	// TenantAdmins receives admin access in every tenant namespace.
	// +optional
	TenantAdmins []string `json:"tenantAdmins,omitempty"`
}

// NetworkingSpec configures tenant network policy.
type NetworkingSpec struct {
	// Egress configures explicit external egress rules.
	// +optional
	Egress EgressSpec `json:"egress,omitempty"`
}

// EgressSpec lists external egress destinations.
type EgressSpec struct {
	// External lists CIDR blocks tenant pods may reach.
	// +optional
	External []ExternalEgress `json:"external,omitempty"`
}

// ExternalEgress is one external egress destination.
type ExternalEgress struct {
	// CIDR is an IPv4 or IPv6 CIDR block.
	// +kubebuilder:validation:MinLength=1
	CIDR string `json:"cidr"`

	// Ports defaults to 443.
	// +optional
	Ports []int32 `json:"ports,omitempty"`

	// Protocol defaults to TCP.
	// +kubebuilder:validation:Enum=TCP;UDP
	// +kubebuilder:default=TCP
	// +optional
	Protocol string `json:"protocol,omitempty"`
}

// SecretsSpec controls how tenant secrets are produced.
type SecretsSpec struct {
	// +kubebuilder:validation:Enum=generated;external
	// +kubebuilder:default=generated
	// +optional
	Mode string `json:"mode,omitempty"`
}

// IdentitySpec configures tenant identity.
type IdentitySpec struct {
	// +optional
	Keycloak KeycloakSpec `json:"keycloak,omitempty"`
}

// KeycloakSpec configures the shared Keycloak instance.
// +kubebuilder:validation:XValidation:rule="!self.enabled || (has(self.url) && self.url.size() > 0 && has(self.adminSecretRef))",message="url and adminSecretRef are required when keycloak is enabled"
type KeycloakSpec struct {
	// Enabled provisions a realm for every tenant.
	// +kubebuilder:default=false
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// URL is the public Keycloak base URL, for example https://id.example.nl.
	// +optional
	URL string `json:"url,omitempty"`

	// AdminSecretRef points at the admin password Secret.
	// +optional
	AdminSecretRef *SecretReference `json:"adminSecretRef,omitempty"`

	// AdminUser is the Keycloak admin username.
	// +kubebuilder:default=admin
	// +optional
	AdminUser string `json:"adminUser,omitempty"`

	// AdminSecretKey is the key in the admin Secret.
	// +kubebuilder:default=admin-password
	// +optional
	AdminSecretKey string `json:"adminSecretKey,omitempty"`

	// RealmPrefix is prepended to the tenant name to form the realm.
	// +kubebuilder:default=mb-
	// +optional
	RealmPrefix string `json:"realmPrefix,omitempty"`
}

// SharedServiceSpec configures a platform-wide shared service.
type SharedServiceSpec struct {
	// Enabled turns the shared service on.
	// +kubebuilder:default=false
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// Mode is managed or external.
	// +kubebuilder:validation:Enum=managed;external;disabled
	// +kubebuilder:default=managed
	// +optional
	Mode string `json:"mode,omitempty"`

	// Namespace is where the operator installs the shared service.
	// +optional
	Namespace string `json:"namespace,omitempty"`

	// Endpoint is the public or in-cluster endpoint.
	// +optional
	Endpoint string `json:"endpoint,omitempty"`

	// Replicas is the desired replica count.
	// +kubebuilder:validation:Minimum=0
	// +optional
	Replicas *int32 `json:"replicas,omitempty"`
}

// TURNSpec configures the shared LiveKit TURN server.
type TURNSpec struct {
	// +kubebuilder:default=false
	// +optional
	Enabled bool `json:"enabled,omitempty"`
}

// LiveKitSharedServiceSpec configures the platform LiveKit instance.
type LiveKitSharedServiceSpec struct {
	SharedServiceSpec `json:",inline"`

	// Recording configures the platform recording output mode.
	// +optional
	Recording RecordingSpec `json:"recording,omitempty"`

	// LoadBalancerIPs pins one external IP per LiveKit shard.
	// +optional
	LoadBalancerIPs []string `json:"loadBalancerIPs,omitempty"`

	// +optional
	TURN TURNSpec `json:"turn,omitempty"`
}

// SharedServicesSpec configures all platform-wide shared services.
type SharedServicesSpec struct {
	// +optional
	Collabora SharedServiceSpec `json:"collabora,omitempty"`

	// +optional
	ClamAV SharedServiceSpec `json:"clamav,omitempty"`

	// +optional
	LiveKit LiveKitSharedServiceSpec `json:"livekit,omitempty"`
}
