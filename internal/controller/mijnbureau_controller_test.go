// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package controller

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
	"github.com/MinBZK/mijn-bureau-operator/internal/tenant"
)

const (
	testPresetMinimal     = "minimal"
	testNamespaceAcmeDocs = "mb-acme-docs"
)

var _ = Describe("MijnBureau Controller", func() {
	ctx := context.Background()

	reconcileTenant := func(name string) {
		reconciler := &MijnBureauReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
		_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())
	}

	getTenant := func(name string) *mijnbureauv1alpha1.MijnBureau {
		var mb mijnbureauv1alpha1.MijnBureau
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name}, &mb)).To(Succeed())
		return &mb
	}

	createPlatform := func(name string) {
		platform := &mijnbureauv1alpha1.MijnBureauPlatform{
			ObjectMeta: metav1.ObjectMeta{Name: name},
		}
		err := k8sClient.Create(ctx, platform)
		if err != nil && !apierrors.IsAlreadyExists(err) {
			Expect(err).NotTo(HaveOccurred())
		}
	}

	createTenant := func(name string, spec mijnbureauv1alpha1.MijnBureauSpec) {
		if spec.Domain == "" {
			spec.Domain = name + ".example.nl"
		}
		if spec.PlatformRef == "" {
			spec.PlatformRef = "default"
		}
		mb := &mijnbureauv1alpha1.MijnBureau{
			ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec:       spec,
		}
		Expect(k8sClient.Create(ctx, mb)).To(Succeed())
	}

	BeforeEach(func() {
		createPlatform("default")
	})

	It("provisions namespaces, quotas, limits and baseline network policies", func() {
		const name = "acme"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
		})
		reconcileTenant(name)

		mb := getTenant(name)
		Expect(mb.Status.Phase).To(Equal(tenant.PhaseReady))
		Expect(mb.Status.Namespaces).To(ConsistOf(
			"mb-acme",
			"mb-acme-bureaublad",
			"mb-acme-collabora",
			testNamespaceAcmeDocs,
			"mb-acme-drive",
			"mb-acme-clamav",
			"mb-acme-livekit",
		))

		condition := meta.FindStatusCondition(mb.Status.Conditions, tenant.ConditionReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionTrue))

		var namespace corev1.Namespace
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testNamespaceAcmeDocs}, &namespace)).To(Succeed())
		Expect(namespace.Labels).To(HaveKeyWithValue(tenant.LabelTenant, name))
		Expect(namespace.Labels).To(HaveKeyWithValue(tenant.LabelApp, "docs"))
		Expect(namespace.Labels).To(HaveKeyWithValue("pod-security.kubernetes.io/enforce", "restricted"))

		var quota corev1.ResourceQuota
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "mijnbureau-quota", Namespace: testNamespaceAcmeDocs}, &quota)).To(Succeed())
		Expect(quota.Spec.Hard).To(HaveKey(corev1.ResourceRequestsCPU))

		var limit corev1.LimitRange
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "mijnbureau-limits", Namespace: testNamespaceAcmeDocs}, &limit)).To(Succeed())
		Expect(limit.Spec.Limits).NotTo(BeEmpty())

		for _, policyName := range []string{"default-deny", "allow-tenant", "allow-dns", "allow-https"} {
			var policy networkingv1.NetworkPolicy
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: policyName, Namespace: testNamespaceAcmeDocs}, &policy)).To(Succeed())
		}

		var seed corev1.Secret
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: tenant.TenantSeedSecretName, Namespace: "mb-acme"}, &seed)).To(Succeed())
		Expect(seed.Data).To(HaveKey(tenant.TenantSeedKey))
	})

	It("honors the preset and app overrides", func() {
		const name = "delta"
		disabled := false
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{
				Preset: testPresetMinimal,
				Overrides: map[string]mijnbureauv1alpha1.AppOverride{
					"drive": {Enabled: &disabled},
				},
			},
		})
		reconcileTenant(name)

		mb := getTenant(name)
		Expect(mb.Status.Namespaces).To(ContainElement("mb-delta-docs"))
		Expect(mb.Status.Namespaces).To(ContainElement("mb-delta-bureaublad"))
		Expect(mb.Status.Namespaces).NotTo(ContainElement("mb-delta-drive"))
	})

	It("does not rotate an existing tenant seed", func() {
		const name = "seedling"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
		})
		reconcileTenant(name)

		var first corev1.Secret
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: tenant.TenantSeedSecretName, Namespace: "mb-seedling"}, &first)).To(Succeed())

		reconcileTenant(name)

		var second corev1.Secret
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: tenant.TenantSeedSecretName, Namespace: "mb-seedling"}, &second)).To(Succeed())
		Expect(second.Data).To(Equal(first.Data))
	})

	It("waits for the referenced platform", func() {
		const name = "beta"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps:        mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
			PlatformRef: "missing-platform",
		})
		reconcileTenant(name)

		mb := getTenant(name)
		Expect(mb.Status.Phase).To(Equal(tenant.PhaseProvisioning))
		condition := meta.FindStatusCondition(mb.Status.Conditions, tenant.ConditionPlatformReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))

		var namespace corev1.Namespace
		err := k8sClient.Get(ctx, types.NamespacedName{Name: "mb-beta"}, &namespace)
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
	})

	It("rejects external secrets until they are implemented", func() {
		const name = "gamma"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps:    mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
			Secrets: mijnbureauv1alpha1.SecretsSpec{Mode: "external"},
		})
		reconcileTenant(name)

		mb := getTenant(name)
		Expect(mb.Status.Phase).To(Equal(tenant.PhaseDegraded))
		condition := meta.FindStatusCondition(mb.Status.Conditions, tenant.ConditionConfigurationValid)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
	})

	It("does not create a namespace for a shared service", func() {
		const name = "eta"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
			Services: mijnbureauv1alpha1.ServicesSpec{
				Collabora: mijnbureauv1alpha1.ServiceSpec{Mode: mijnbureauv1alpha1.ServiceModeShared},
			},
		})
		reconcileTenant(name)

		mb := getTenant(name)
		Expect(mb.Status.Namespaces).NotTo(ContainElement("mb-eta-collabora"))
		Expect(mb.Status.Namespaces).To(ContainElement("mb-eta-clamav"))
	})

	It("keeps the control namespace on Retain deletion", func() {
		const name = "epsilon"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps:           mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
			DeletionPolicy: "Retain",
		})
		reconcileTenant(name)

		mb := getTenant(name)
		Expect(k8sClient.Delete(ctx, mb)).To(Succeed())
		reconcileTenant(name)

		Eventually(func() bool {
			var deleted mijnbureauv1alpha1.MijnBureau
			err := k8sClient.Get(ctx, types.NamespacedName{Name: name}, &deleted)
			return apierrors.IsNotFound(err)
		}, 5*time.Second, 100*time.Millisecond).Should(BeTrue())

		var control corev1.Namespace
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "mb-epsilon"}, &control)).To(Succeed())

		var app corev1.Namespace
		err := k8sClient.Get(ctx, types.NamespacedName{Name: "mb-epsilon-docs"}, &app)
		Expect(err == nil || apierrors.IsNotFound(err)).To(BeTrue())
		if err == nil {
			Expect(app.DeletionTimestamp).NotTo(BeNil())
		}
	})

	It("deletes the control namespace on Delete deletion", func() {
		const name = "zeta"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps:           mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
			DeletionPolicy: "Delete",
		})
		reconcileTenant(name)

		mb := getTenant(name)
		Expect(k8sClient.Delete(ctx, mb)).To(Succeed())
		reconcileTenant(name)

		Eventually(func() bool {
			var deleted mijnbureauv1alpha1.MijnBureau
			err := k8sClient.Get(ctx, types.NamespacedName{Name: name}, &deleted)
			return apierrors.IsNotFound(err)
		}, 5*time.Second, 100*time.Millisecond).Should(BeTrue())

		var control corev1.Namespace
		err := k8sClient.Get(ctx, types.NamespacedName{Name: "mb-zeta"}, &control)
		Expect(err == nil || apierrors.IsNotFound(err)).To(BeTrue())
		if err == nil {
			Expect(control.DeletionTimestamp).NotTo(BeNil())
		}
	})

	It("rejects shared LiveKit with tenant-scoped Egress through CRD validation", func() {
		spec := mijnbureauv1alpha1.MijnBureauSpec{
			Domain:      "invalid.example.nl",
			PlatformRef: "default",
			Apps:        mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
			Services: mijnbureauv1alpha1.ServicesSpec{
				LiveKit: mijnbureauv1alpha1.LiveKitServiceSpec{
					ServiceSpec: mijnbureauv1alpha1.ServiceSpec{Mode: mijnbureauv1alpha1.ServiceModeShared},
					Recording:   mijnbureauv1alpha1.RecordingSpec{Mode: mijnbureauv1alpha1.RecordingModeTenantEgress},
				},
			},
		}
		mb := &mijnbureauv1alpha1.MijnBureau{
			ObjectMeta: metav1.ObjectMeta{Name: "invalid"},
			Spec:       spec,
		}
		err := k8sClient.Create(ctx, mb)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("tenantEgress"))
	})

	AfterEach(func() {
		names := []string{"acme", "delta", "seedling", "beta", "gamma", "eta", "epsilon", "zeta"}
		for _, name := range names {
			var mb mijnbureauv1alpha1.MijnBureau
			if err := k8sClient.Get(ctx, types.NamespacedName{Name: name}, &mb); err != nil {
				continue
			}
			if mb.DeletionTimestamp.IsZero() {
				_ = k8sClient.Delete(ctx, &mb)
			}
			reconciler := &MijnBureauReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
			_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		}
	})
})
