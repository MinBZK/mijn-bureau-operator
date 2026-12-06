// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package controller

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/recorder"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const platformConditionReady = "Ready"

// MijnBureauPlatformReconciler reconciles the shared platform services.
type MijnBureauPlatformReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder recorder.EventRecorder
}

// +kubebuilder:rbac:groups=mijnbureau.overheid.nl,resources=mijnbureauplatforms,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=mijnbureau.overheid.nl,resources=mijnbureauplatforms/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=mijnbureau.overheid.nl,resources=mijnbureauplatforms/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// Reconcile validates the platform configuration. Shared service workloads are
// added in a later milestone.
func (r *MijnBureauPlatformReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var platform mijnbureauv1alpha1.MijnBureauPlatform
	if err := r.Get(ctx, req.NamespacedName, &platform); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !platform.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	if platform.Spec.Identity.Keycloak.Enabled &&
		platform.Spec.Identity.Keycloak.AdminUser == "admin" &&
		r.Recorder != nil {
		r.Recorder.Eventf(&platform, nil, corev1.EventTypeWarning, "MasterAdminAccount", "Validate",
			"Use a dedicated Keycloak admin account with realm-management permissions instead of the master admin")
	}

	platform.Status.ObservedGeneration = platform.Generation
	if err := validatePlatform(&platform); err != nil {
		meta.SetStatusCondition(&platform.Status.Conditions, metav1.Condition{
			Type:               platformConditionReady,
			Status:             metav1.ConditionFalse,
			Reason:             "InvalidConfiguration",
			Message:            err.Error(),
			ObservedGeneration: platform.Generation,
		})
		platform.Status.Phase = "Degraded"
		if statusErr := r.Status().Update(ctx, &platform); statusErr != nil {
			return ctrl.Result{}, statusErr
		}
		return ctrl.Result{}, nil
	}

	meta.SetStatusCondition(&platform.Status.Conditions, metav1.Condition{
		Type:               platformConditionReady,
		Status:             metav1.ConditionTrue,
		Reason:             "Reconciled",
		Message:            "platform configuration is valid",
		ObservedGeneration: platform.Generation,
	})
	platform.Status.Phase = "Ready"
	if err := r.Status().Update(ctx, &platform); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("platform reconciled")
	return ctrl.Result{}, nil
}

func validatePlatform(platform *mijnbureauv1alpha1.MijnBureauPlatform) error {
	services := map[string]mijnbureauv1alpha1.SharedServiceSpec{
		"collabora": platform.Spec.SharedServices.Collabora,
		"clamav":    platform.Spec.SharedServices.ClamAV,
		"livekit":   platform.Spec.SharedServices.LiveKit.SharedServiceSpec,
	}
	for name, service := range services {
		if !service.Enabled {
			continue
		}
		if service.Mode == "external" && service.Endpoint == "" {
			return fmt.Errorf("sharedServices.%s.endpoint is required when mode is external", name)
		}
	}
	return nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *MijnBureauPlatformReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&mijnbureauv1alpha1.MijnBureauPlatform{}).
		Named("mijnbureauplatform").
		Complete(r)
}
