// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	"fmt"
	"regexp"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	maxTenantNameLength = 46
	secretsModeExternal = "external"
)

var tenantNamePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// Validate checks constraints that the CRD schema cannot express.
func Validate(mb *mijnbureauv1alpha1.MijnBureau) error {
	if len(mb.Name) > maxTenantNameLength {
		return fmt.Errorf("tenant name %q is longer than %d characters", mb.Name, maxTenantNameLength)
	}
	if !tenantNamePattern.MatchString(mb.Name) {
		return fmt.Errorf("tenant name %q must be a lowercase DNS label", mb.Name)
	}
	if mb.Spec.PlatformRef == "" {
		return fmt.Errorf("spec.platformRef must not be empty")
	}
	if mb.Spec.Secrets.Mode == secretsModeExternal {
		return fmt.Errorf("spec.secrets.mode external is not implemented yet")
	}
	return nil
}
