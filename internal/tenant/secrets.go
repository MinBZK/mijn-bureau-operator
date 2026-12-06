// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	// TenantSeedSecretName holds the per-tenant secret seed.
	TenantSeedSecretName = "mijnbureau-tenant-seed" //nolint:gosec // Secret name, not a credential.

	// TenantSeedKey is the key inside the seed Secret.
	TenantSeedKey = "seed"
)

// DesiredSeedSecret builds a new tenant seed Secret.
func DesiredSeedSecret(mb *mijnbureauv1alpha1.MijnBureau) (*corev1.Secret, error) {
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return nil, fmt.Errorf("generate tenant seed: %w", err)
	}

	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      TenantSeedSecretName,
			Namespace: ControlNamespace(mb.Name),
			Labels:    TenantLabels(mb.Name),
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			TenantSeedKey: []byte(base64.StdEncoding.EncodeToString(seed)),
		},
	}, nil
}

// ReadSeed returns the decoded tenant seed.
func ReadSeed(ctx context.Context, c client.Client, mb *mijnbureauv1alpha1.MijnBureau) ([]byte, error) {
	var secret corev1.Secret
	if err := c.Get(ctx, types.NamespacedName{Name: TenantSeedSecretName, Namespace: ControlNamespace(mb.Name)}, &secret); err != nil {
		return nil, fmt.Errorf("get tenant seed: %w", err)
	}
	encoded, ok := secret.Data[TenantSeedKey]
	if !ok {
		return nil, fmt.Errorf("tenant seed secret has no %q key", TenantSeedKey)
	}
	seed, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil {
		return nil, fmt.Errorf("decode tenant seed: %w", err)
	}
	return seed, nil
}

// DeriveSecret produces a deterministic per-purpose secret from the tenant seed.
func DeriveSecret(seed []byte, parts ...string) string {
	mac := hmac.New(sha256.New, seed)
	_, _ = mac.Write([]byte(strings.Join(parts, ":")))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))[:32]
}

// EnsureSeedSecret creates the tenant seed once. It never rotates an existing
// seed on reconcile.
func EnsureSeedSecret(ctx context.Context, c client.Client, mb *mijnbureauv1alpha1.MijnBureau) error {
	var existing corev1.Secret
	err := c.Get(ctx, types.NamespacedName{Name: TenantSeedSecretName, Namespace: ControlNamespace(mb.Name)}, &existing)
	if err == nil {
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return fmt.Errorf("get tenant seed: %w", err)
	}

	seed, err := DesiredSeedSecret(mb)
	if err != nil {
		return err
	}
	if err := c.Create(ctx, seed); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create tenant seed: %w", err)
	}
	return nil
}
