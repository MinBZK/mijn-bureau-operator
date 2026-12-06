// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	// ConditionPlatformReady reports whether the referenced platform exists.
	ConditionPlatformReady = "PlatformReady"
	// ConditionConfigurationValid reports whether the tenant spec is usable.
	ConditionConfigurationValid = "ConfigurationValid"
	// ConditionNamespacesReady reports whether all namespaces exist.
	ConditionNamespacesReady = "NamespacesReady"
	// ConditionQuotasReady reports whether quotas and limits exist.
	ConditionQuotasReady = "QuotasReady"
	// ConditionServiceAccountsReady reports whether default ServiceAccounts disable token automount.
	ConditionServiceAccountsReady = "ServiceAccountsReady"
	// ConditionHelmRBACReady reports whether the per-tenant Helm identity exists.
	ConditionHelmRBACReady = "HelmRBACReady"
	// ConditionNetworkPoliciesReady reports whether baseline policies exist.
	ConditionNetworkPoliciesReady = "NetworkPoliciesReady"
	// ConditionSecretsReady reports whether the tenant seed exists.
	ConditionSecretsReady = "SecretsReady"
	// ConditionIdentityReady reports whether the tenant Keycloak realm exists.
	ConditionIdentityReady = "IdentityReady"
	// ConditionDataPlaneReady reports whether PostgreSQL, Valkey and object storage exist.
	ConditionDataPlaneReady = "DataPlaneReady"
	// ConditionDocsReady reports whether the docs release is ready.
	ConditionDocsReady = "DocsReady"
	// ConditionReady is the aggregate readiness condition.
	ConditionReady = "Ready"
)

const (
	PhaseProvisioning = "Provisioning"
	PhaseReady        = "Ready"
	PhaseDegraded     = "Degraded"
	PhaseDeleting     = "Deleting"
)

var readinessConditions = []string{
	ConditionPlatformReady,
	ConditionConfigurationValid,
	ConditionNamespacesReady,
	ConditionQuotasReady,
	ConditionServiceAccountsReady,
	ConditionHelmRBACReady,
	ConditionNetworkPoliciesReady,
	ConditionSecretsReady,
	ConditionIdentityReady,
	ConditionDataPlaneReady,
	ConditionDocsReady,
}

// SetCondition updates one status condition.
func SetCondition(mb *mijnbureauv1alpha1.MijnBureau, conditionType string, status metav1.ConditionStatus, reason, message string) {
	meta.SetStatusCondition(&mb.Status.Conditions, metav1.Condition{
		Type:               conditionType,
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: mb.Generation,
	})
}

// SetReady updates the aggregate Ready condition from the readiness conditions.
func SetReady(mb *mijnbureauv1alpha1.MijnBureau) {
	ready := true
	message := "tenant is ready"
	for _, conditionType := range readinessConditions {
		condition := meta.FindStatusCondition(mb.Status.Conditions, conditionType)
		if condition == nil || condition.Status != metav1.ConditionTrue {
			ready = false
			if condition != nil && condition.Message != "" {
				message = condition.Message
			}
			break
		}
	}

	if ready {
		SetCondition(mb, ConditionReady, metav1.ConditionTrue, "Reconciled", message)
		mb.Status.Phase = PhaseReady
		return
	}
	SetCondition(mb, ConditionReady, metav1.ConditionFalse, "NotReady", message)
	mb.Status.Phase = PhaseProvisioning
}

// SetDegraded marks the tenant degraded with a reason.
func SetDegraded(mb *mijnbureauv1alpha1.MijnBureau, reason, message string) {
	SetCondition(mb, ConditionReady, metav1.ConditionFalse, reason, message)
	mb.Status.Phase = PhaseDegraded
}
