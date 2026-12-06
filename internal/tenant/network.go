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
	networkPolicyDefaultDeny = "default-deny"
	networkPolicyAllowTenant = "allow-tenant"
	networkPolicyAllowDNS    = "allow-dns"
	networkPolicyAllowHTTPS  = "allow-https"
)

// DesiredNetworkPolicies builds the baseline network isolation for a namespace.
func DesiredNetworkPolicies(mb *mijnbureauv1alpha1.MijnBureau, namespace string) []networkingv1.NetworkPolicy {
	labels := TenantLabels(mb.Name)
	tenantSelector := &metav1.LabelSelector{
		MatchLabels: map[string]string{LabelTenant: mb.Name},
	}
	tcp := corev1.ProtocolTCP
	udp := corev1.ProtocolUDP
	port53 := intstr.FromInt32(53)
	port443 := intstr.FromInt32(443)

	return []networkingv1.NetworkPolicy{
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
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      networkPolicyAllowHTTPS,
				Namespace: namespace,
				Labels:    labels,
			},
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{},
				Egress: []networkingv1.NetworkPolicyEgressRule{
					{
						To: []networkingv1.NetworkPolicyPeer{
							{IPBlock: &networkingv1.IPBlock{CIDR: "0.0.0.0/0"}},
							{IPBlock: &networkingv1.IPBlock{CIDR: "::/0"}},
						},
						Ports: []networkingv1.NetworkPolicyPort{
							{Protocol: &tcp, Port: &port443},
						},
					},
				},
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			},
		},
	}
}
