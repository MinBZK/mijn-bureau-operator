// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	"testing"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

func testTenant() *mijnbureauv1alpha1.MijnBureau {
	mb := &mijnbureauv1alpha1.MijnBureau{}
	mb.Name = "acme"
	mb.Spec.Domain = "acme.example.nl"
	return mb
}

func TestDeriveDocsSecretsIsDeterministic(t *testing.T) {
	mb := testTenant()
	seed := []byte("tenant-seed")
	first := DeriveDocsSecrets(mb, seed)
	second := DeriveDocsSecrets(mb, seed)

	if first != second {
		t.Fatalf("derived secrets are not deterministic: %#v != %#v", first, second)
	}
	if first.DBPassword == first.CachePassword {
		t.Fatal("expected different secrets for different purposes")
	}
	if first.SuperUserEmail != "admin@acme.example.nl" {
		t.Fatalf("unexpected superuser email: %s", first.SuperUserEmail)
	}
}

func TestDocsValues(t *testing.T) {
	mb := testTenant()
	platform := &mijnbureauv1alpha1.MijnBureauPlatform{}
	platform.Name = "default"
	secrets := DeriveDocsSecrets(mb, []byte("tenant-seed"))
	values := DocsValues(mb, secrets, platform)

	backend, ok := values["backend"].(map[string]any)
	if !ok {
		t.Fatal("backend values are missing")
	}
	env, ok := backend["envVars"].(map[string]any)
	if !ok {
		t.Fatal("backend envVars are missing")
	}
	if got := env["DB_HOST"]; got != "acme-pg-rw.mb-acme.svc.cluster.local" {
		t.Fatalf("unexpected DB_HOST: %v", got)
	}
	if got := env["AWS_S3_ENDPOINT_URL"]; got != "http://acme-seaweedfs.mb-acme.svc.cluster.local:8333" {
		t.Fatalf("unexpected S3 endpoint: %v", got)
	}
	if got := env["OIDC_OP_JWKS_ENDPOINT"]; got != "https://id.acme.example.nl/realms/mb-acme/protocol/openid-connect/certs" {
		t.Fatalf("unexpected OIDC JWKS endpoint: %v", got)
	}
	if got := values["clusterDomain"]; got != "cluster.local" {
		t.Fatalf("unexpected cluster domain: %v", got)
	}
}
