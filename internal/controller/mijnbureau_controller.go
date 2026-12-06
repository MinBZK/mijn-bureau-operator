// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package controller

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
	"github.com/MinBZK/mijn-bureau-operator/internal/helm"
	"github.com/MinBZK/mijn-bureau-operator/internal/tenant"
)

const tenantFinalizer = "mijnbureau.overheid.nl/tenant-cleanup"

// MijnBureauReconciler reconciles a MijnBureau tenant.
type MijnBureauReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Helm   helm.Installer
}

// +kubebuilder:rbac:groups=mijnbureau.overheid.nl,resources=mijnbureaus,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=mijnbureau.overheid.nl,resources=mijnbureaus/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=mijnbureau.overheid.nl,resources=mijnbureaus/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets;configmaps;services;serviceaccounts;persistentvolumeclaims,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=resourcequotas;limitranges,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=deployments;statefulsets;daemonsets;replicasets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=batch,resources=jobs;cronjobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=autoscaling,resources=horizontalpodautoscalers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=policy,resources=poddisruptionbudgets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies;ingresses,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=roles;rolebindings,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=postgresql.cnpg.io,resources=clusters;databases;backups;scheduledbackups;poolers;imagecatalogs;clusterimagecatalogs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=gateway.networking.k8s.io,resources=httproutes;gateways,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cert-manager.io,resources=certificates,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=servicemonitors;prometheusrules,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=velero.io,resources=schedules,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=storage.k8s.io,resources=storageclasses,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// Reconcile provisions one tenant.
func (r *MijnBureauReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var mb mijnbureauv1alpha1.MijnBureau
	if err := r.Get(ctx, req.NamespacedName, &mb); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if !mb.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, &mb)
	}

	if !controllerutil.ContainsFinalizer(&mb, tenantFinalizer) {
		controllerutil.AddFinalizer(&mb, tenantFinalizer)
		if err := r.Update(ctx, &mb); err != nil {
			return ctrl.Result{}, err
		}
	}

	if err := tenant.Validate(&mb); err != nil {
		tenant.SetCondition(&mb, tenant.ConditionConfigurationValid, metav1.ConditionFalse, "InvalidConfiguration", err.Error())
		tenant.SetDegraded(&mb, "InvalidConfiguration", err.Error())
		mb.Status.ObservedGeneration = mb.Generation
		if statusErr := r.Status().Update(ctx, &mb); statusErr != nil {
			return ctrl.Result{}, statusErr
		}
		return ctrl.Result{}, nil
	}
	tenant.SetCondition(&mb, tenant.ConditionConfigurationValid, metav1.ConditionTrue, "Valid", "tenant configuration is valid")

	var platform mijnbureauv1alpha1.MijnBureauPlatform
	if err := r.Get(ctx, types.NamespacedName{Name: mb.Spec.PlatformRef}, &platform); err != nil {
		if !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		tenant.SetCondition(&mb, tenant.ConditionPlatformReady, metav1.ConditionFalse, "PlatformNotFound",
			fmt.Sprintf("MijnBureauPlatform %q was not found", mb.Spec.PlatformRef))
		tenant.SetReady(&mb)
		mb.Status.ObservedGeneration = mb.Generation
		if statusErr := r.Status().Update(ctx, &mb); statusErr != nil {
			return ctrl.Result{}, statusErr
		}
		log.Info("waiting for platform", "platform", mb.Spec.PlatformRef)
		return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
	}
	tenant.SetCondition(&mb, tenant.ConditionPlatformReady, metav1.ConditionTrue, "PlatformAvailable", "referenced platform exists")

	namespaces := tenant.DesiredNamespaces(&mb)
	if err := r.ensureNamespaces(ctx, &mb, namespaces); err != nil {
		return r.fail(ctx, &mb, tenant.ConditionNamespacesReady, "NamespaceError", err)
	}
	tenant.SetCondition(&mb, tenant.ConditionNamespacesReady, metav1.ConditionTrue, "NamespacesReady", "tenant namespaces exist")

	if err := r.ensureQuotas(ctx, &mb, namespaces); err != nil {
		return r.fail(ctx, &mb, tenant.ConditionQuotasReady, "QuotaError", err)
	}
	tenant.SetCondition(&mb, tenant.ConditionQuotasReady, metav1.ConditionTrue, "QuotasReady", "resource quotas and limits exist")

	if err := r.ensureDefaultServiceAccounts(ctx, &mb, namespaces); err != nil {
		return r.fail(ctx, &mb, tenant.ConditionServiceAccountsReady, "ServiceAccountError", err)
	}
	tenant.SetCondition(&mb, tenant.ConditionServiceAccountsReady, metav1.ConditionTrue, "ServiceAccountsReady", "default ServiceAccounts disable token automount")

	if err := r.ensureNetworkPolicies(ctx, &mb, &platform, namespaces); err != nil {
		return r.fail(ctx, &mb, tenant.ConditionNetworkPoliciesReady, "NetworkPolicyError", err)
	}
	tenant.SetCondition(&mb, tenant.ConditionNetworkPoliciesReady, metav1.ConditionTrue, "NetworkPoliciesReady", "baseline network policies exist")

	if err := tenant.EnsureSeedSecret(ctx, r.Client, &mb); err != nil {
		return r.fail(ctx, &mb, tenant.ConditionSecretsReady, "SecretError", err)
	}
	tenant.SetCondition(&mb, tenant.ConditionSecretsReady, metav1.ConditionTrue, "SecretsReady", "tenant seed secret exists")

	if err := r.ensureDocs(ctx, &mb, &platform); err != nil {
		return ctrl.Result{}, err
	}

	mb.Status.Namespaces = namespaces
	mb.Status.ObservedGeneration = mb.Generation
	tenant.SetReady(&mb)
	if err := r.Status().Update(ctx, &mb); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("tenant reconciled", "namespaces", len(namespaces), "phase", mb.Status.Phase)
	return ctrl.Result{}, nil
}

func (r *MijnBureauReconciler) ensureDocs(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, platform *mijnbureauv1alpha1.MijnBureauPlatform) error {
	if r.Helm == nil {
		tenant.SetCondition(mb, tenant.ConditionIdentityReady, metav1.ConditionTrue, "Skipped", "Helm installer is not configured")
		tenant.SetCondition(mb, tenant.ConditionDataPlaneReady, metav1.ConditionTrue, "Skipped", "Helm installer is not configured")
		tenant.SetCondition(mb, tenant.ConditionDocsReady, metav1.ConditionTrue, "Skipped", "Helm installer is not configured")
		return nil
	}

	if !slices.Contains(tenant.EnabledApps(mb), "docs") {
		tenant.SetCondition(mb, tenant.ConditionIdentityReady, metav1.ConditionTrue, "NotRequired", "docs is disabled")
		tenant.SetCondition(mb, tenant.ConditionDataPlaneReady, metav1.ConditionTrue, "NotRequired", "docs is disabled")
		tenant.SetCondition(mb, tenant.ConditionDocsReady, metav1.ConditionTrue, "NotRequired", "docs is disabled")
		return nil
	}

	seed, err := tenant.ReadSeed(ctx, r.Client, mb)
	if err != nil {
		return r.failDocs(ctx, mb, tenant.ConditionDataPlaneReady, "SeedError", err)
	}
	secrets := tenant.DeriveDocsSecrets(mb, seed)
	control := tenant.ControlNamespace(mb.Name)
	docsNamespace := tenant.AppNamespace(mb.Name, "docs")

	dataPlane := []struct {
		namespace   string
		releaseName string
		chartName   string
		values      map[string]any
	}{
		{
			namespace:   control,
			releaseName: tenant.PGClusterName(mb) + "-credentials",
			chartName:   "cnpg-cluster-credentials",
			values:      tenant.DocsCredentialsValues(mb, secrets),
		},
		{
			namespace:   control,
			releaseName: tenant.PGClusterName(mb),
			chartName:   "cluster",
			values:      tenant.DocsClusterValues(mb),
		},
		{
			namespace:   control,
			releaseName: tenant.SeaweedFSName(mb),
			chartName:   "seaweedfs",
			values:      tenant.DocsSeaweedFSValues(mb, secrets),
		},
		{
			namespace:   docsNamespace,
			releaseName: "docs-valkey",
			chartName:   "valkey",
			values:      tenant.DocsValkeyValues(secrets),
		},
	}

	for _, release := range dataPlane {
		if err := r.Helm.InstallOrUpgrade(ctx, release.namespace, release.releaseName, release.chartName, release.values); err != nil {
			return r.failDocs(ctx, mb, tenant.ConditionDataPlaneReady, "HelmError", err)
		}
	}
	tenant.SetCondition(mb, tenant.ConditionDataPlaneReady, metav1.ConditionTrue, "DataPlaneReady", "PostgreSQL, Valkey and object storage are installed")

	if err := r.ensureKeycloakRealm(ctx, mb, platform, secrets); err != nil {
		return err
	}

	if err := r.Helm.InstallOrUpgrade(ctx, docsNamespace, "docs", "docs", tenant.DocsValues(mb, secrets, platform)); err != nil {
		return r.failDocs(ctx, mb, tenant.ConditionDocsReady, "HelmError", err)
	}
	tenant.SetCondition(mb, tenant.ConditionDocsReady, metav1.ConditionTrue, "DocsReady", "docs release is installed")
	if mb.Status.Endpoints == nil {
		mb.Status.Endpoints = map[string]string{}
	}
	mb.Status.Endpoints["docs"] = "https://" + tenant.DocsHost(mb)
	return nil
}

func (r *MijnBureauReconciler) ensureKeycloakRealm(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, platform *mijnbureauv1alpha1.MijnBureauPlatform, secrets tenant.DocsSecrets) error {
	if !platform.Spec.Identity.Keycloak.Enabled {
		tenant.SetCondition(mb, tenant.ConditionIdentityReady, metav1.ConditionTrue, "NotRequired", "shared Keycloak is disabled")
		return nil
	}
	if platform.Spec.Identity.Keycloak.URL == "" || platform.Spec.Identity.Keycloak.AdminSecretRef == nil {
		return r.failDocs(ctx, mb, tenant.ConditionIdentityReady, "KeycloakNotConfigured", errors.New("keycloak URL and adminSecretRef are required"))
	}

	ref := platform.Spec.Identity.Keycloak.AdminSecretRef
	var adminSecret corev1.Secret
	if err := r.Get(ctx, types.NamespacedName{Name: ref.Name, Namespace: ref.Namespace}, &adminSecret); err != nil {
		return r.failDocs(ctx, mb, tenant.ConditionIdentityReady, "KeycloakAdminSecretError", err)
	}
	adminPassword, ok := adminSecret.Data[tenant.KeycloakAdminSecretKey(platform)]
	if !ok {
		return r.failDocs(ctx, mb, tenant.ConditionIdentityReady, "KeycloakAdminSecretError",
			fmt.Errorf("secret %s/%s has no %q key", ref.Namespace, ref.Name, tenant.KeycloakAdminSecretKey(platform)))
	}

	desiredSecret := tenant.DesiredKeycloakAdminSecret(mb, string(adminPassword))
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: desiredSecret.Name, Namespace: desiredSecret.Namespace},
	}
	if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, secret, func() error {
		secret.Labels = desiredSecret.Labels
		secret.Type = desiredSecret.Type
		secret.StringData = desiredSecret.StringData
		return nil
	}); err != nil {
		return r.failDocs(ctx, mb, tenant.ConditionIdentityReady, "KeycloakAdminSecretError", err)
	}

	// The admin password and the generated realm client secret are only needed
	// while the import Job runs. Remove them after every attempt.
	defer func() {
		namespace := tenant.ControlNamespace(mb.Name)
		_ = r.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: desiredSecret.Name, Namespace: namespace}})
		_ = r.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: mb.Name + "-keycloak-realm", Namespace: namespace}})
		_ = r.Delete(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: mb.Name + "-keycloak-realm", Namespace: namespace}})
	}()

	if err := r.Helm.InstallOrUpgrade(ctx, tenant.ControlNamespace(mb.Name), mb.Name+"-keycloak-realm", "keycloak-config-cli", tenant.KeycloakRealmValues(mb, secrets, platform)); err != nil {
		return r.failDocs(ctx, mb, tenant.ConditionIdentityReady, "KeycloakRealmError", err)
	}
	tenant.SetCondition(mb, tenant.ConditionIdentityReady, metav1.ConditionTrue, "IdentityReady", "Keycloak realm is imported")
	return nil
}

func (r *MijnBureauReconciler) failDocs(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, conditionType, reason string, err error) error {
	tenant.SetCondition(mb, conditionType, metav1.ConditionFalse, reason, err.Error())
	tenant.SetDegraded(mb, reason, err.Error())
	mb.Status.ObservedGeneration = mb.Generation
	if statusErr := r.Status().Update(ctx, mb); statusErr != nil {
		return statusErr
	}
	return err
}

func (r *MijnBureauReconciler) ensureNamespaces(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, namespaces []string) error {
	control := tenant.ControlNamespace(mb.Name)
	for _, name := range namespaces {
		app, service := "", ""
		if name != control {
			suffix := strings.TrimPrefix(name, control+"-")
			switch suffix {
			case "collabora", "clamav", "livekit":
				service = suffix
			default:
				app = suffix
			}
		}

		var namespace corev1.Namespace
		err := r.Get(ctx, types.NamespacedName{Name: name}, &namespace)
		if apierrors.IsNotFound(err) {
			namespace = corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name:   name,
					Labels: tenant.NamespaceLabels(mb.Name, app, service),
				},
			}
			if err := r.Create(ctx, &namespace); err != nil {
				return fmt.Errorf("create namespace %s: %w", name, err)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("get namespace %s: %w", name, err)
		}

		changed := false
		if namespace.Labels == nil {
			namespace.Labels = map[string]string{}
		}
		for key, value := range tenant.NamespaceLabels(mb.Name, app, service) {
			if namespace.Labels[key] != value {
				namespace.Labels[key] = value
				changed = true
			}
		}
		if changed {
			if err := r.Update(ctx, &namespace); err != nil {
				return fmt.Errorf("update namespace %s: %w", name, err)
			}
		}
	}
	return nil
}

func (r *MijnBureauReconciler) ensureQuotas(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, namespaces []string) error {
	for _, namespace := range namespaces {
		desiredQuota := tenant.DesiredResourceQuota(mb, namespace)
		quota := &corev1.ResourceQuota{ObjectMeta: metav1.ObjectMeta{Name: desiredQuota.Name, Namespace: namespace}}
		if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, quota, func() error {
			quota.Labels = desiredQuota.Labels
			quota.Spec = desiredQuota.Spec
			return nil
		}); err != nil {
			return fmt.Errorf("ensure resource quota in %s: %w", namespace, err)
		}

		desiredLimit := tenant.DesiredLimitRange(mb, namespace)
		limit := &corev1.LimitRange{ObjectMeta: metav1.ObjectMeta{Name: desiredLimit.Name, Namespace: namespace}}
		if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, limit, func() error {
			limit.Labels = desiredLimit.Labels
			limit.Spec = desiredLimit.Spec
			return nil
		}); err != nil {
			return fmt.Errorf("ensure limit range in %s: %w", namespace, err)
		}
	}
	return nil
}

func (r *MijnBureauReconciler) ensureDefaultServiceAccounts(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, namespaces []string) error {
	for _, namespace := range namespaces {
		serviceAccount := &corev1.ServiceAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: namespace},
		}
		if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, serviceAccount, func() error {
			if serviceAccount.Labels == nil {
				serviceAccount.Labels = map[string]string{}
			}
			maps.Copy(serviceAccount.Labels, tenant.TenantLabels(mb.Name))
			automount := false
			serviceAccount.AutomountServiceAccountToken = &automount
			return nil
		}); err != nil {
			return fmt.Errorf("ensure default service account in %s: %w", namespace, err)
		}
	}
	return nil
}

func (r *MijnBureauReconciler) ensureNetworkPolicies(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, platform *mijnbureauv1alpha1.MijnBureauPlatform, namespaces []string) error {
	for _, namespace := range namespaces {
		for _, desired := range tenant.DesiredNetworkPolicies(mb, platform, namespace) {
			policy := &networkingv1.NetworkPolicy{
				ObjectMeta: metav1.ObjectMeta{Name: desired.Name, Namespace: desired.Namespace},
			}
			if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, policy, func() error {
				policy.Labels = desired.Labels
				policy.Spec = desired.Spec
				return nil
			}); err != nil {
				return fmt.Errorf("ensure network policy %s/%s: %w", namespace, desired.Name, err)
			}
		}
	}
	return nil
}

func (r *MijnBureauReconciler) fail(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, conditionType, reason string, err error) (ctrl.Result, error) {
	tenant.SetCondition(mb, conditionType, metav1.ConditionFalse, reason, err.Error())
	tenant.SetDegraded(mb, reason, err.Error())
	mb.Status.ObservedGeneration = mb.Generation
	if statusErr := r.Status().Update(ctx, mb); statusErr != nil {
		return ctrl.Result{}, statusErr
	}
	return ctrl.Result{}, err
}

func (r *MijnBureauReconciler) reconcileDelete(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau) (ctrl.Result, error) {
	control := tenant.ControlNamespace(mb.Name)
	for _, namespace := range tenant.DesiredNamespaces(mb) {
		if mb.Spec.DeletionPolicy == "Retain" && namespace == control {
			continue
		}

		var obj corev1.Namespace
		err := r.Get(ctx, types.NamespacedName{Name: namespace}, &obj)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return ctrl.Result{}, err
		}
		if !obj.DeletionTimestamp.IsZero() {
			continue
		}
		if err := r.Delete(ctx, &obj); err != nil && !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
	}

	if controllerutil.RemoveFinalizer(mb, tenantFinalizer) {
		if err := r.Update(ctx, mb); err != nil {
			return ctrl.Result{}, client.IgnoreNotFound(err)
		}
	}
	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *MijnBureauReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&mijnbureauv1alpha1.MijnBureau{}).
		Named("mijnbureau").
		Complete(r)
}
