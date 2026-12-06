// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	testPlatformValid   = "valid-platform"
	testPlatformInvalid = "invalid-platform"
)

var _ = Describe("MijnBureauPlatform Controller", func() {
	ctx := context.Background()

	reconcilePlatform := func(name string) {
		reconciler := &MijnBureauPlatformReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
		_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())
	}

	It("marks a valid platform ready", func() {
		platform := &mijnbureauv1alpha1.MijnBureauPlatform{
			ObjectMeta: metav1.ObjectMeta{Name: testPlatformValid},
		}
		Expect(k8sClient.Create(ctx, platform)).To(Succeed())
		reconcilePlatform(testPlatformValid)

		var result mijnbureauv1alpha1.MijnBureauPlatform
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testPlatformValid}, &result)).To(Succeed())
		Expect(result.Status.Phase).To(Equal("Ready"))
		condition := meta.FindStatusCondition(result.Status.Conditions, platformConditionReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionTrue))
	})

	It("rejects an external shared service without an endpoint", func() {
		platform := &mijnbureauv1alpha1.MijnBureauPlatform{
			ObjectMeta: metav1.ObjectMeta{Name: testPlatformInvalid},
			Spec: mijnbureauv1alpha1.MijnBureauPlatformSpec{
				SharedServices: mijnbureauv1alpha1.SharedServicesSpec{
					ClamAV: mijnbureauv1alpha1.SharedServiceSpec{
						Enabled: true,
						Mode:    "external",
					},
				},
			},
		}
		Expect(k8sClient.Create(ctx, platform)).To(Succeed())
		reconcilePlatform(testPlatformInvalid)

		var result mijnbureauv1alpha1.MijnBureauPlatform
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testPlatformInvalid}, &result)).To(Succeed())
		Expect(result.Status.Phase).To(Equal("Degraded"))
		condition := meta.FindStatusCondition(result.Status.Conditions, platformConditionReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
	})

	AfterEach(func() {
		for _, name := range []string{testPlatformValid, testPlatformInvalid} {
			var platform mijnbureauv1alpha1.MijnBureauPlatform
			if err := k8sClient.Get(ctx, types.NamespacedName{Name: name}, &platform); err == nil {
				_ = k8sClient.Delete(ctx, &platform)
			}
		}
	})
})
