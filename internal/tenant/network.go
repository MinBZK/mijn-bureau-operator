// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	networkPolicyDefaultDeny   = "default-deny"
	networkPolicyAllowTenant   = "allow-tenant"
	networkPolicyAllowDNS      = "allow-dns"
	networkPolicyAllowKeycloak = "allow-keycloak"
	networkPolicyAllowExternal = "allow-external"
)

// DesiredNetworkPolicies builds the baseline network isolation for a namespace.
func DesiredNetworkPolicies(
	mb *mijnbureauv1alpha1.MijnBureau,
	platform *mijnbureauv1alpha1.MijnBureauPlatform,
	namespace string,
) []networkingv1.NetworkPolicy {
	labels := TenantLabels(mb.Name)
	tenantSelector := &metav1.LabelSelector{
		MatchLabels: map[string]string{LabelTenant: mb.Name},
	}
	tcp := corev1.ProtocolTCP
	udp := corev1.ProtocolUDP
	port53 := intstr.FromInt32(53)

	policies := []networkingv1.NetworkPolicy{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      networkPolicyDefaultDeny,
				Namespace: namespace,
				Labels:    labels,
			},
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{},
				PolicyTypes: []networkingv1.PolicyType{
					networkingv1.PolicyTypeIngress,
					networkingv1.PolicyTypeEgress,
				},
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      networkPolicyAllowTenant,
				Namespace: namespace,
				Labels:    labels,
			},
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{},
				Ingress: []networkingv1.NetworkPolicyIngressRule{
					{
						From: []networkingv1.NetworkPolicyPeer{
							{NamespaceSelector: tenantSelector},
						},
					},
				},
				Egress: []networkingv1.NetworkPolicyEgressRule{
					{
						To: []networkingv1.NetworkPolicyPeer{
							{NamespaceSelector: tenantSelector},
						},
					},
				},
				PolicyTypes: []networkingv1.PolicyType{
					networkingv1.PolicyTypeIngress,
					networkingv1.PolicyTypeEgress,
				},
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      networkPolicyAllowDNS,
				Namespace: namespace,
				Labels:    labels,
			},
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{},
				Egress: []networkingv1.NetworkPolicyEgressRule{
					{
						To: []networkingv1.NetworkPolicyPeer{
							{
								NamespaceSelector: &metav1.LabelSelector{
									MatchLabels: map[string]string{
										"kubernetes.io/metadata.name": "kube-system",
									},
								},
							},
						},
						Ports: []networkingv1.NetworkPolicyPort{
							{Protocol: &udp, Port: &port53},
							{Protocol: &tcp, Port: &port53},
						},
					},
				},
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			},
		},
	}

	if platform.Spec.Identity.Keycloak.Enabled && platform.Spec.Identity.Keycloak.AdminSecretRef != nil {
		keycloakNamespace := platform.Spec.Identity.Keycloak.AdminSecretRef.Namespace
		if keycloakNamespace != "" {
			ports := []networkingv1.NetworkPolicyPort{
				{Protocol: &tcp, Port: portPtr(443)},
				{Protocol: &tcp, Port: portPtr(80)},
				{Protocol: &tcp, Port: portPtr(8080)},
			}
			policies = append(policies, networkingv1.NetworkPolicy{
				ObjectMeta: metav1.ObjectMeta{
					Name:      networkPolicyAllowKeycloak,
					Namespace: namespace,
					Labels:    labels,
				},
				Spec: networkingv1.NetworkPolicySpec{
					PodSelector: metav1.LabelSelector{},
					Egress: []networkingv1.NetworkPolicyEgressRule{
						{
							To: []networkingv1.NetworkPolicyPeer{
								{
									NamespaceSelector: &metav1.LabelSelector{
										MatchLabels: map[string]string{
											"kubernetes.io/metadata.name": keycloakNamespace,
										},
									},
								},
							},
							Ports: ports,
						},
					},
					PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
				},
			})
		}
	}

	externalRules := make([]networkingv1.NetworkPolicyEgressRule, 0, len(mb.Spec.Networking.Egress.External))
	for _, egress := range mb.Spec.Networking.Egress.External {
		protocol := corev1.ProtocolTCP
		if egress.Protocol == "UDP" {
			protocol = corev1.ProtocolUDP
		}
		ports := egress.Ports
		if len(ports) == 0 {
			ports = []int32{443}
		}
		networkPorts := make([]networkingv1.NetworkPolicyPort, 0, len(ports))
		for _, port := range ports {
			networkPorts = append(networkPorts, networkingv1.NetworkPolicyPort{
				Protocol: &protocol,
				Port:     portPtr(port),
			})
		}
		externalRules = append(externalRules, networkingv1.NetworkPolicyEgressRule{
			To: []networkingv1.NetworkPolicyPeer{
				{IPBlock: &networkingv1.IPBlock{CIDR: egress.CIDR}},
			},
			Ports: networkPorts,
		})
	}

	if len(externalRules) > 0 {
		policies = append(policies, networkingv1.NetworkPolicy{
			ObjectMeta: metav1.ObjectMeta{
				Name:      networkPolicyAllowExternal,
				Namespace: namespace,
				Labels:    labels,
			},
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{},
				Egress:      externalRules,
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			},
		})
	}

	return policies
}

func portPtr(port int32) *intstr.IntOrString {
	value := intstr.FromInt32(port)
	return &value
}
