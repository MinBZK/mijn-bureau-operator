// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	resourceQuotaName = "mijnbureau-quota"
	limitRangeName    = "mijnbureau-limits"
	quantity4Gi       = "4Gi"
	quantity8Gi       = "8Gi"
)

// ResourceProfile describes the per-namespace quota for a tenant profile.
type ResourceProfile struct {
	RequestsCPU        string
	RequestsMemory     string
	LimitsCPU          string
	LimitsMemory       string
	PersistentVolumes  string
	RequestsStorage    string
	DefaultRequestCPU  string
	DefaultRequestMem  string
	DefaultLimitCPU    string
	DefaultLimitMemory string
	MaxCPU             string
	MaxMemory          string
}

var resourceProfiles = map[string]ResourceProfile{
	"small": {
		RequestsCPU:        "1",
		RequestsMemory:     "2Gi",
		LimitsCPU:          "2",
		LimitsMemory:       quantity4Gi,
		PersistentVolumes:  "5",
		RequestsStorage:    "20Gi",
		DefaultRequestCPU:  "100m",
		DefaultRequestMem:  "128Mi",
		DefaultLimitCPU:    "1",
		DefaultLimitMemory: "1Gi",
		MaxCPU:             "2",
		MaxMemory:          quantity4Gi,
	},
	"medium": {
		RequestsCPU:        "2",
		RequestsMemory:     quantity4Gi,
		LimitsCPU:          "4",
		LimitsMemory:       quantity8Gi,
		PersistentVolumes:  "10",
		RequestsStorage:    "50Gi",
		DefaultRequestCPU:  "250m",
		DefaultRequestMem:  "256Mi",
		DefaultLimitCPU:    "2",
		DefaultLimitMemory: "2Gi",
		MaxCPU:             "4",
		MaxMemory:          quantity8Gi,
	},
	"large": {
		RequestsCPU:        "4",
		RequestsMemory:     quantity8Gi,
		LimitsCPU:          "8",
		LimitsMemory:       "16Gi",
		PersistentVolumes:  "20",
		RequestsStorage:    "100Gi",
		DefaultRequestCPU:  "500m",
		DefaultRequestMem:  "512Mi",
		DefaultLimitCPU:    "4",
		DefaultLimitMemory: quantity4Gi,
		MaxCPU:             "8",
		MaxMemory:          "16Gi",
	},
}

// Profile returns the resource profile for a name, defaulting to medium.
func Profile(name string) ResourceProfile {
	if profile, ok := resourceProfiles[name]; ok {
		return profile
	}
	return resourceProfiles["medium"]
}

// DesiredResourceQuota builds the per-namespace quota.
func DesiredResourceQuota(mb *mijnbureauv1alpha1.MijnBureau, namespace string) *corev1.ResourceQuota {
	profile := Profile(mb.Spec.Resources.Profile)
	return &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      resourceQuotaName,
			Namespace: namespace,
			Labels:    TenantLabels(mb.Name),
		},
		Spec: corev1.ResourceQuotaSpec{
			Hard: corev1.ResourceList{
				corev1.ResourceRequestsCPU:            resource.MustParse(profile.RequestsCPU),
				corev1.ResourceRequestsMemory:         resource.MustParse(profile.RequestsMemory),
				corev1.ResourceLimitsCPU:              resource.MustParse(profile.LimitsCPU),
				corev1.ResourceLimitsMemory:           resource.MustParse(profile.LimitsMemory),
				corev1.ResourcePersistentVolumeClaims: resource.MustParse(profile.PersistentVolumes),
				corev1.ResourceRequestsStorage:        resource.MustParse(profile.RequestsStorage),
			},
		},
	}
}

// DesiredLimitRange builds the per-namespace container defaults.
func DesiredLimitRange(mb *mijnbureauv1alpha1.MijnBureau, namespace string) *corev1.LimitRange {
	profile := Profile(mb.Spec.Resources.Profile)
	return &corev1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{
			Name:      limitRangeName,
			Namespace: namespace,
			Labels:    TenantLabels(mb.Name),
		},
		Spec: corev1.LimitRangeSpec{
			Limits: []corev1.LimitRangeItem{
				{
					Type: corev1.LimitTypeContainer,
					DefaultRequest: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse(profile.DefaultRequestCPU),
						corev1.ResourceMemory: resource.MustParse(profile.DefaultRequestMem),
					},
					Default: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse(profile.DefaultLimitCPU),
						corev1.ResourceMemory: resource.MustParse(profile.DefaultLimitMemory),
					},
					Max: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse(profile.MaxCPU),
						corev1.ResourceMemory: resource.MustParse(profile.MaxMemory),
					},
				},
			},
		},
	}
}
