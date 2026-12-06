// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

// HelmServiceAccountName is the ServiceAccount Helm impersonates per tenant.
func HelmServiceAccountName(mb *mijnbureauv1alpha1.MijnBureau) string {
	return mb.Name + "-helm"
}

// HelmImpersonationUser is the username passed to the Helm SDK.
func HelmImpersonationUser(mb *mijnbureauv1alpha1.MijnBureau) string {
	return "system:serviceaccount:" + ControlNamespace(mb.Name) + ":" + HelmServiceAccountName(mb)
}

// DesiredHelmServiceAccount is the tenant Helm identity.
func DesiredHelmServiceAccount(mb *mijnbureauv1alpha1.MijnBureau) *corev1.ServiceAccount {
	automount := false
	return &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      HelmServiceAccountName(mb),
			Namespace: ControlNamespace(mb.Name),
			Labels:    TenantLabels(mb.Name),
		},
		AutomountServiceAccountToken: &automount,
	}
}

// DesiredHelmRole grants the chart resources in one tenant namespace.
func DesiredHelmRole(mb *mijnbureauv1alpha1.MijnBureau, namespace string) *rbacv1.Role {
	return &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      HelmServiceAccountName(mb),
			Namespace: namespace,
			Labels:    TenantLabels(mb.Name),
		},
		Rules: HelmRoleRules(),
	}
}

// DesiredHelmRoleBinding binds the tenant Helm identity in one namespace.
func DesiredHelmRoleBinding(mb *mijnbureauv1alpha1.MijnBureau, namespace string) *rbacv1.RoleBinding {
	return &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      HelmServiceAccountName(mb),
			Namespace: namespace,
			Labels:    TenantLabels(mb.Name),
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: rbacv1.GroupName,
			Kind:     "Role",
			Name:     HelmServiceAccountName(mb),
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      rbacv1.ServiceAccountKind,
				Name:      HelmServiceAccountName(mb),
				Namespace: ControlNamespace(mb.Name),
			},
		},
	}
}

// HelmRoleRules returns the namespaced resources the tenant charts create.
func HelmRoleRules() []rbacv1.PolicyRule {
	full := []string{"get", "list", "watch", "create", "update", "patch", "delete"}
	return []rbacv1.PolicyRule{
		{
			APIGroups: []string{""},
			Resources: []string{"configmaps", "secrets", "services", "serviceaccounts", "persistentvolumeclaims"},
			Verbs:     full,
		},
		{
			APIGroups: []string{""},
			Resources: []string{"pods"},
			Verbs:     []string{"get", "list", "watch"},
		},
		{
			APIGroups: []string{""},
			Resources: []string{"pods/log"},
			Verbs:     []string{"get"},
		},
		{
			APIGroups: []string{""},
			Resources: []string{"events"},
			Verbs:     []string{"create", "patch"},
		},
		{
			APIGroups: []string{"apps"},
			Resources: []string{"deployments", "statefulsets", "daemonsets", "replicasets"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"batch"},
			Resources: []string{"jobs", "cronjobs"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"autoscaling"},
			Resources: []string{"horizontalpodautoscalers"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"policy"},
			Resources: []string{"poddisruptionbudgets"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"networking.k8s.io"},
			Resources: []string{"networkpolicies", "ingresses"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"rbac.authorization.k8s.io"},
			Resources: []string{"roles", "rolebindings"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"postgresql.cnpg.io"},
			Resources: []string{"clusters", "databases", "backups", "scheduledbackups", "poolers", "imagecatalogs"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"gateway.networking.k8s.io"},
			Resources: []string{"httproutes", "gateways"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"cert-manager.io"},
			Resources: []string{"certificates"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"monitoring.coreos.com"},
			Resources: []string{"servicemonitors", "prometheusrules"},
			Verbs:     full,
		},
		{
			APIGroups: []string{"velero.io"},
			Resources: []string{"schedules"},
			Verbs:     full,
		},
	}
}
