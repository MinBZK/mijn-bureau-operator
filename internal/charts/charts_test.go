// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package charts

import "testing"

func TestLoadBundle(t *testing.T) {
	bundle, err := Load()
	if err != nil {
		t.Fatalf("load chart bundle: %v", err)
	}

	for _, name := range []string{
		"docs",
		"cluster",
		"cnpg-cluster-credentials",
		"seaweedfs",
		"valkey",
		"keycloakx",
		"keycloak-config-cli",
	} {
		if _, err := bundle.Get(name); err != nil {
			t.Errorf("expected chart %q in the bundle: %v", name, err)
		}
	}
}
