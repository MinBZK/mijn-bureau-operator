// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package controller

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
	"github.com/MinBZK/mijn-bureau-operator/internal/tenant"
)

const (
	testPresetMinimal         = "minimal"
	testNamespaceAcmeDocs     = "mb-acme-docs"
	testKeycloakNamespace     = "keycloak-system"
	testPlatformDefault       = "default"
	testDefaultServiceAccount = "default"
	testHelmServiceAccount    = "acme-helm"
	testDocsApp               = "docs"
	testControlNamespace      = "mb-acme"
)

type fakeInstaller struct {
	releases          []string
	impersonatedUsers []string
	values            map[string]map[string]any
	failOn            string
}

type fakeReadiness struct {
	cnpgReady bool
	docsReady bool
}

func (f fakeReadiness) CNPGReady(_ context.Context, _ *mijnbureauv1alpha1.MijnBureau) (bool, string, error) {
	return f.cnpgReady, "", nil
}

func (f fakeReadiness) DocsWorkloadsReady(_ context.Context, _ *mijnbureauv1alpha1.MijnBureau) (bool, string, error) {
	return f.docsReady, "", nil
}

func (f *fakeInstaller) InstallOrUpgrade(_ context.Context, namespace, releaseName, chartName, impersonateUser string, values map[string]any) error {
	if f.values == nil {
		f.values = make(map[string]map[string]any)
	}
	f.releases = append(f.releases, namespace+"/"+releaseName+"/"+chartName)
	f.impersonatedUsers = append(f.impersonatedUsers, impersonateUser)
	f.values[releaseName] = values
	if f.failOn != "" && releaseName == f.failOn {
		return errors.New("install failed")
	}
	return nil
}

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
			spec.PlatformRef = testPlatformDefault
		}
		mb := &mijnbureauv1alpha1.MijnBureau{
			ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec:       spec,
		}
		Expect(k8sClient.Create(ctx, mb)).To(Succeed())
	}

	BeforeEach(func() {
		createPlatform(testPlatformDefault)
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
		Expect(namespace.Labels).To(HaveKeyWithValue(tenant.LabelApp, testDocsApp))
		Expect(namespace.Labels).To(HaveKeyWithValue("pod-security.kubernetes.io/enforce", "restricted"))

		var quota corev1.ResourceQuota
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "mijnbureau-quota", Namespace: testNamespaceAcmeDocs}, &quota)).To(Succeed())
		Expect(quota.Spec.Hard).To(HaveKey(corev1.ResourceRequestsCPU))

		var limit corev1.LimitRange
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "mijnbureau-limits", Namespace: testNamespaceAcmeDocs}, &limit)).To(Succeed())
		Expect(limit.Spec.Limits).NotTo(BeEmpty())

		for _, policyName := range []string{"default-deny", "allow-tenant", "allow-dns"} {
			var policy networkingv1.NetworkPolicy
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: policyName, Namespace: testNamespaceAcmeDocs}, &policy)).To(Succeed())
		}
		var missingPolicy networkingv1.NetworkPolicy
		err := k8sClient.Get(ctx, types.NamespacedName{Name: "allow-https", Namespace: testNamespaceAcmeDocs}, &missingPolicy)
		Expect(apierrors.IsNotFound(err)).To(BeTrue())

		var serviceAccount corev1.ServiceAccount
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testDefaultServiceAccount, Namespace: testNamespaceAcmeDocs}, &serviceAccount)).To(Succeed())
		Expect(serviceAccount.AutomountServiceAccountToken).NotTo(BeNil())
		Expect(*serviceAccount.AutomountServiceAccountToken).To(BeFalse())

		var helmServiceAccount corev1.ServiceAccount
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testHelmServiceAccount, Namespace: testControlNamespace}, &helmServiceAccount)).To(Succeed())
		var helmRole rbacv1.Role
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testHelmServiceAccount, Namespace: testNamespaceAcmeDocs}, &helmRole)).To(Succeed())
		var helmRoleBinding rbacv1.RoleBinding
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testHelmServiceAccount, Namespace: testNamespaceAcmeDocs}, &helmRoleBinding)).To(Succeed())
		Expect(helmRoleBinding.Subjects).To(ContainElement(rbacv1.Subject{
			Kind:      rbacv1.ServiceAccountKind,
			Name:      testHelmServiceAccount,
			Namespace: testControlNamespace,
		}))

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

	It("installs the docs data plane and docs release", func() {
		const name = "docsflow"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
		})

		installer := &fakeInstaller{}
		reconciler := &MijnBureauReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Helm: installer, Readiness: fakeReadiness{cnpgReady: true, docsReady: true}}
		_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())

		Expect(installer.releases).To(ConsistOf(
			"mb-docsflow/docsflow-pg-credentials/cnpg-cluster-credentials",
			"mb-docsflow/docsflow-pg/cluster",
			"mb-docsflow/docsflow-seaweedfs/seaweedfs",
			"mb-docsflow-docs/docs-valkey/valkey",
			"mb-docsflow-docs/docs/docs",
		))
		Expect(installer.impersonatedUsers).To(ConsistOf(
			"system:serviceaccount:mb-docsflow:docsflow-helm",
			"system:serviceaccount:mb-docsflow:docsflow-helm",
			"system:serviceaccount:mb-docsflow:docsflow-helm",
			"system:serviceaccount:mb-docsflow:docsflow-helm",
			"system:serviceaccount:mb-docsflow:docsflow-helm",
		))

		mb := getTenant(name)
		Expect(mb.Status.Phase).To(Equal(tenant.PhaseReady))
		Expect(mb.Status.Endpoints).To(HaveKeyWithValue(testDocsApp, "https://docs.docsflow.example.nl"))

		docsValues := installer.values[testDocsApp]
		backend, ok := docsValues["backend"].(map[string]any)
		Expect(ok).To(BeTrue())
		env, ok := backend["envVars"].(map[string]any)
		Expect(ok).To(BeTrue())
		Expect(env["DB_HOST"]).To(Equal("docsflow-pg-rw.mb-docsflow.svc.cluster.local"))
		Expect(env["AWS_S3_ENDPOINT_URL"]).To(Equal("http://docsflow-seaweedfs.mb-docsflow.svc.cluster.local:8333"))
	})

	It("provisions the shared Keycloak realm and injects it into docs", func() {
		const name = "kctest"

		keycloakNamespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testKeycloakNamespace}}
		if err := k8sClient.Create(ctx, keycloakNamespace); err != nil && !apierrors.IsAlreadyExists(err) {
			Expect(err).NotTo(HaveOccurred())
		}
		adminSecret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "keycloak-admin", Namespace: testKeycloakNamespace},
			Data:       map[string][]byte{"admin-password": []byte("admin-secret")},
		}
		if err := k8sClient.Create(ctx, adminSecret); err != nil && !apierrors.IsAlreadyExists(err) {
			Expect(err).NotTo(HaveOccurred())
		}
		platform := &mijnbureauv1alpha1.MijnBureauPlatform{
			ObjectMeta: metav1.ObjectMeta{Name: "keycloak-platform"},
			Spec: mijnbureauv1alpha1.MijnBureauPlatformSpec{
				Identity: mijnbureauv1alpha1.IdentitySpec{
					Keycloak: mijnbureauv1alpha1.KeycloakSpec{
						Enabled: true,
						URL:     "https://id.example.nl",
						AdminSecretRef: &mijnbureauv1alpha1.SecretReference{
							Name:      "keycloak-admin",
							Namespace: testKeycloakNamespace,
						},
					},
				},
			},
		}
		if err := k8sClient.Create(ctx, platform); err != nil && !apierrors.IsAlreadyExists(err) {
			Expect(err).NotTo(HaveOccurred())
		}

		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps:        mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
			PlatformRef: "keycloak-platform",
		})

		installer := &fakeInstaller{}
		reconciler := &MijnBureauReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Helm: installer, Readiness: fakeReadiness{cnpgReady: true, docsReady: true}}
		_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())

		Expect(installer.releases).To(ContainElement("mb-kctest/kctest-keycloak-realm/keycloak-config-cli"))

		realmValues, ok := installer.values["kctest-keycloak-realm"]
		Expect(ok).To(BeTrue())
		keycloakValues, ok := realmValues["keycloak"].(map[string]any)
		Expect(ok).To(BeTrue())
		Expect(keycloakValues["existingSecret"]).To(Equal("kctest-keycloak-admin"))

		var adminCopy corev1.Secret
		err = k8sClient.Get(ctx, types.NamespacedName{Name: "kctest-keycloak-admin", Namespace: "mb-kctest"}, &adminCopy)
		Expect(apierrors.IsNotFound(err)).To(BeTrue())

		mb := getTenant(name)
		condition := meta.FindStatusCondition(mb.Status.Conditions, tenant.ConditionIdentityReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionTrue))

		backend, ok := installer.values[testDocsApp]["backend"].(map[string]any)
		Expect(ok).To(BeTrue())
		env, ok := backend["envVars"].(map[string]any)
		Expect(ok).To(BeTrue())
		Expect(env["OIDC_OP_JWKS_ENDPOINT"]).To(Equal("https://id.example.nl/realms/mb-kctest/protocol/openid-connect/certs"))
	})

	It("marks docs degraded when the docs release fails", func() {
		const name = "docsfail"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
		})

		installer := &fakeInstaller{failOn: testDocsApp}
		reconciler := &MijnBureauReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Helm: installer, Readiness: fakeReadiness{cnpgReady: true, docsReady: true}}
		_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).To(HaveOccurred())

		mb := getTenant(name)
		Expect(mb.Status.Phase).To(Equal(tenant.PhaseDegraded))
		condition := meta.FindStatusCondition(mb.Status.Conditions, tenant.ConditionDocsReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
	})

	It("creates explicit external egress policies", func() {
		const name = "egress"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
			Networking: mijnbureauv1alpha1.NetworkingSpec{
				Egress: mijnbureauv1alpha1.EgressSpec{
					External: []mijnbureauv1alpha1.ExternalEgress{
						{CIDR: "203.0.113.0/24", Ports: []int32{443, 8443}},
					},
				},
			},
		})
		reconcileTenant(name)

		var policy networkingv1.NetworkPolicy
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "allow-external", Namespace: "mb-egress-docs"}, &policy)).To(Succeed())
		Expect(policy.Spec.Egress).To(HaveLen(1))
		Expect(policy.Spec.Egress[0].To[0].IPBlock.CIDR).To(Equal("203.0.113.0/24"))
	})

	It("waits for the database before installing docs", func() {
		const name = "waiting"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
		})

		installer := &fakeInstaller{}
		reconciler := &MijnBureauReconciler{
			Client:    k8sClient,
			Scheme:    k8sClient.Scheme(),
			Helm:      installer,
			Readiness: fakeReadiness{cnpgReady: false, docsReady: true},
		}
		_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())

		mb := getTenant(name)
		Expect(mb.Status.Phase).To(Equal(tenant.PhaseProvisioning))
		condition := meta.FindStatusCondition(mb.Status.Conditions, tenant.ConditionDataPlaneReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(installer.releases).NotTo(ContainElement("mb-waiting-docs/docs/docs"))
	})

	It("waits for docs workloads before marking docs ready", func() {
		const name = "docswait"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
		})

		installer := &fakeInstaller{}
		reconciler := &MijnBureauReconciler{
			Client:    k8sClient,
			Scheme:    k8sClient.Scheme(),
			Helm:      installer,
			Readiness: fakeReadiness{cnpgReady: true, docsReady: false},
		}
		_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())

		mb := getTenant(name)
		Expect(mb.Status.Phase).To(Equal(tenant.PhaseProvisioning))
		condition := meta.FindStatusCondition(mb.Status.Conditions, tenant.ConditionDocsReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(mb.Status.Endpoints).NotTo(HaveKey(testDocsApp))
		Expect(installer.releases).To(ContainElement("mb-docswait-docs/docs/docs"))
	})

	It("checks docs workload readiness and maps tenant Deployments", func() {
		const name = "readycheck"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
		})
		reconcileTenant(name)

		replicas := int32(1)
		deployment := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: "docs-backend", Namespace: "mb-readycheck-docs"},
			Spec: appsv1.DeploymentSpec{
				Replicas: &replicas,
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": testDocsApp}},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": testDocsApp}},
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{Name: testDocsApp, Image: "nginx"}},
					},
				},
			},
		}
		Expect(k8sClient.Create(ctx, deployment)).To(Succeed())
		deployment.Status = appsv1.DeploymentStatus{
			Replicas:          1,
			ReadyReplicas:     1,
			AvailableReplicas: 1,
		}
		Expect(k8sClient.Status().Update(ctx, deployment)).To(Succeed())

		readiness := &clientReadiness{client: k8sClient}
		ready, message, err := readiness.DocsWorkloadsReady(ctx, getTenant(name))
		Expect(err).NotTo(HaveOccurred())
		Expect(ready).To(BeTrue(), message)

		reconciler := &MijnBureauReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
		requests := reconciler.mapTenantResource(ctx, deployment)
		Expect(requests).To(HaveLen(1))
		Expect(requests[0].Name).To(Equal(name))

		deployment.Status = appsv1.DeploymentStatus{}
		Expect(k8sClient.Status().Update(ctx, deployment)).To(Succeed())
		ready, message, err = readiness.DocsWorkloadsReady(ctx, getTenant(name))
		Expect(err).NotTo(HaveOccurred())
		Expect(ready).To(BeFalse())
		Expect(message).To(ContainSubstring("docs-backend"))
	})

	It("checks CNPG cluster readiness", func() {
		const name = "cnpgcheck"
		createTenant(name, mijnbureauv1alpha1.MijnBureauSpec{
			Apps: mijnbureauv1alpha1.AppsSpec{Preset: testPresetMinimal},
		})
		reconcileTenant(name)

		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "postgresql.cnpg.io",
			Version: "v1",
			Kind:    "Cluster",
		})
		cluster.SetName("cnpgcheck-pg")
		cluster.SetNamespace("mb-cnpgcheck")
		Expect(k8sClient.Create(ctx, cluster)).To(Succeed())
		cluster.Object["status"] = map[string]any{
			"conditions": []any{map[string]any{"type": "Ready", "status": "True"}},
		}
		Expect(k8sClient.Status().Update(ctx, cluster)).To(Succeed())

		readiness := &clientReadiness{client: k8sClient}
		ready, message, err := readiness.CNPGReady(ctx, getTenant(name))
		Expect(err).NotTo(HaveOccurred())
		Expect(ready).To(BeTrue(), message)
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
			PlatformRef: testPlatformDefault,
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
		names := []string{"acme", "delta", "seedling", "beta", "gamma", "eta", "epsilon", "zeta", "docsflow", "docsfail", "kctest", "egress", "waiting", "docswait", "readycheck", "cnpgcheck"}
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
