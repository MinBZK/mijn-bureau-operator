// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	"slices"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	// NamespacePrefix is prepended to every tenant namespace.
	NamespacePrefix = "mb-"

	psaLabelPrefix = "pod-security.kubernetes.io/"
	psaRestricted  = "restricted"

	// LabelTenant marks all namespaces owned by a tenant.
	LabelTenant = "mijnbureau.overheid.nl/tenant"

	// LabelApp marks the app a namespace belongs to.
	LabelApp = "mijnbureau.overheid.nl/app"

	// LabelService marks a dedicated service namespace.
	LabelService = "mijnbureau.overheid.nl/service"

	// LabelManagedBy identifies the owning operator.
	LabelManagedBy = "app.kubernetes.io/managed-by"

	// LabelName is the standard Kubernetes name label.
	LabelName = "app.kubernetes.io/name"

	// LabelPartOf is the standard Kubernetes part-of label.
	LabelPartOf = "app.kubernetes.io/part-of"
)

// ControlNamespace is the tenant control and data-plane namespace.
func ControlNamespace(tenant string) string {
	return NamespacePrefix + tenant
}

// AppNamespace is the namespace for one app group.
func AppNamespace(tenant, app string) string {
	return ControlNamespace(tenant) + "-" + app
}

// ServiceNamespace is the namespace for one dedicated supporting service.
func ServiceNamespace(tenant, service string) string {
	return ControlNamespace(tenant) + "-" + service
}

// DesiredNamespaces returns all namespaces a tenant should own.
func DesiredNamespaces(mb *mijnbureauv1alpha1.MijnBureau) []string {
	seen := make(map[string]bool)
	namespaces := make([]string, 0, 20)

	add := func(namespace string) {
		if seen[namespace] {
			return
		}
		seen[namespace] = true
		namespaces = append(namespaces, namespace)
	}

	add(ControlNamespace(mb.Name))
	for _, app := range EnabledApps(mb) {
		add(AppNamespace(mb.Name, app))
	}

	services := []struct {
		name string
		mode mijnbureauv1alpha1.ServiceMode
	}{
		{name: "collabora", mode: mb.Spec.Services.Collabora.Mode},
		{name: "clamav", mode: mb.Spec.Services.ClamAV.Mode},
		{name: "livekit", mode: mb.Spec.Services.LiveKit.Mode},
	}
	for _, service := range services {
		if EffectiveServiceMode(service.mode) == mijnbureauv1alpha1.ServiceModeDedicated {
			add(ServiceNamespace(mb.Name, service.name))
		}
	}

	// Keep the control namespace first and sort the rest for deterministic status.
	if len(namespaces) > 1 {
		slices.Sort(namespaces[1:])
	}
	return namespaces
}

// TenantLabels returns the common labels for tenant-owned resources.
func TenantLabels(tenant string) map[string]string {
	return map[string]string{
		LabelName:      "mijnbureau",
		LabelManagedBy: "mijnbureau-operator",
		LabelPartOf:    "mijnbureau",
		LabelTenant:    tenant,
	}
}

// NamespaceLabels returns the labels for a tenant namespace.
func NamespaceLabels(tenant, app, service string) map[string]string {
	labels := TenantLabels(tenant)
	labels[psaLabelPrefix+"enforce"] = psaRestricted
	labels[psaLabelPrefix+"audit"] = psaRestricted
	labels[psaLabelPrefix+"warn"] = psaRestricted
	if app != "" {
		labels[LabelApp] = app
	}
	if service != "" {
		labels[LabelService] = service
	}
	return labels
}

// EffectiveServiceMode treats an unset mode as dedicated.
func EffectiveServiceMode(mode mijnbureauv1alpha1.ServiceMode) mijnbureauv1alpha1.ServiceMode {
	if mode == "" {
		return mijnbureauv1alpha1.ServiceModeDedicated
	}
	return mode
}
