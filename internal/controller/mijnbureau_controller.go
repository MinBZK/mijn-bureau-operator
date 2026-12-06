// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package controller

import (
	"context"
	"fmt"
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
	"github.com/MinBZK/mijn-bureau-operator/internal/tenant"
)

const tenantFinalizer = "mijnbureau.nl/tenant-cleanup"

// MijnBureauReconciler reconciles a MijnBureau tenant.
type MijnBureauReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=mijnbureau.nl,resources=mijnbureaus,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=mijnbureau.nl,resources=mijnbureaus/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=mijnbureau.nl,resources=mijnbureaus/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=resourcequotas,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=limitranges,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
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

	if err := r.ensureNetworkPolicies(ctx, &mb, namespaces); err != nil {
		return r.fail(ctx, &mb, tenant.ConditionNetworkPoliciesReady, "NetworkPolicyError", err)
	}
	tenant.SetCondition(&mb, tenant.ConditionNetworkPoliciesReady, metav1.ConditionTrue, "NetworkPoliciesReady", "baseline network policies exist")

	if err := tenant.EnsureSeedSecret(ctx, r.Client, &mb); err != nil {
		return r.fail(ctx, &mb, tenant.ConditionSecretsReady, "SecretError", err)
	}
	tenant.SetCondition(&mb, tenant.ConditionSecretsReady, metav1.ConditionTrue, "SecretsReady", "tenant seed secret exists")

	mb.Status.Namespaces = namespaces
	mb.Status.ObservedGeneration = mb.Generation
	tenant.SetReady(&mb)
	if err := r.Status().Update(ctx, &mb); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("tenant reconciled", "namespaces", len(namespaces), "phase", mb.Status.Phase)
	return ctrl.Result{}, nil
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

func (r *MijnBureauReconciler) ensureNetworkPolicies(ctx context.Context, mb *mijnbureauv1alpha1.MijnBureau, namespaces []string) error {
	for _, namespace := range namespaces {
		for _, desired := range tenant.DesiredNetworkPolicies(mb, namespace) {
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
