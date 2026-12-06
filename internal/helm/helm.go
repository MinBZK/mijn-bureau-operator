// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

// Package helm installs embedded charts with the Helm SDK.
package helm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"helm.sh/helm/v4/pkg/action"
	chartv2 "helm.sh/helm/v4/pkg/chart/v2"
	"helm.sh/helm/v4/pkg/cli"
	"helm.sh/helm/v4/pkg/kube"
	"helm.sh/helm/v4/pkg/release"
	"helm.sh/helm/v4/pkg/storage/driver"

	"github.com/MinBZK/mijn-bureau-operator/internal/charts"
)

const valuesHashLabel = "mijnbureau.overheid.nl/values-hash"

// Installer installs and upgrades chart releases.
type Installer interface {
	InstallOrUpgrade(ctx context.Context, namespace, releaseName, chartName, impersonateUser string, values map[string]any) error
}

// Client is the real Helm SDK installer.
type Client struct {
	bundle  *charts.Bundle
	timeout time.Duration
}

// NewClient creates a Helm client backed by the embedded chart bundle.
func NewClient(bundle *charts.Bundle) *Client {
	return &Client{
		bundle:  bundle,
		timeout: 10 * time.Minute,
	}
}

// InstallOrUpgrade installs a chart or upgrades an existing release. The
// release is skipped when the chart version and values hash are unchanged, so
// readiness requeues do not re-run Helm hooks and migrations.
func (c *Client) InstallOrUpgrade(ctx context.Context, namespace, releaseName, chartName, impersonateUser string, values map[string]any) error {
	chart, err := c.bundle.Get(chartName)
	if err != nil {
		return err
	}

	hash, err := valuesHash(values)
	if err != nil {
		return fmt.Errorf("hash values for %s/%s: %w", namespace, releaseName, err)
	}

	settings := cli.New()
	settings.SetNamespace(namespace)
	if impersonateUser != "" {
		settings.KubeAsUser = impersonateUser
	}

	cfg := action.NewConfiguration()
	if err := cfg.Init(settings.RESTClientGetter(), namespace, "secret"); err != nil {
		return fmt.Errorf("init helm configuration for %s/%s: %w", namespace, releaseName, err)
	}

	current, err := action.NewGet(cfg).Run(releaseName)
	if err == nil {
		if releaseIsCurrent(current, chart.Metadata.Version, hash) {
			return nil
		}
	} else if !errors.Is(err, driver.ErrReleaseNotFound) {
		return fmt.Errorf("get helm release %s/%s: %w", namespace, releaseName, err)
	}

	if current == nil {
		install := action.NewInstall(cfg)
		install.Namespace = namespace
		install.ReleaseName = releaseName
		install.CreateNamespace = false
		install.ServerSideApply = true
		install.WaitStrategy = kube.HookOnlyStrategy
		install.WaitForJobs = true
		install.Timeout = c.timeout
		install.Description = "mijnbureau reconcile"
		install.Labels = map[string]string{valuesHashLabel: hash}
		if _, err := install.RunWithContext(ctx, chart, values); err != nil {
			return fmt.Errorf("install %s/%s: %w", namespace, releaseName, err)
		}
		return nil
	}

	upgrade := action.NewUpgrade(cfg)
	upgrade.Namespace = namespace
	upgrade.WaitStrategy = kube.HookOnlyStrategy
	upgrade.WaitForJobs = true
	upgrade.Timeout = c.timeout
	upgrade.RollbackOnFailure = true
	upgrade.Description = "mijnbureau reconcile"
	upgrade.Labels = map[string]string{valuesHashLabel: hash}
	if _, err := upgrade.RunWithContext(ctx, releaseName, chart, values); err != nil {
		return fmt.Errorf("upgrade %s/%s: %w", namespace, releaseName, err)
	}
	return nil
}

func releaseIsCurrent(current release.Releaser, chartVersion, hash string) bool {
	accessor, ok := current.(release.Accessor)
	if !ok {
		return false
	}
	if accessor.Status() != "deployed" {
		return false
	}
	if accessor.Labels()[valuesHashLabel] != hash {
		return false
	}
	chart, ok := accessor.Chart().(*chartv2.Chart)
	if !ok {
		return false
	}
	return chart.Metadata.Version == chartVersion
}

func valuesHash(values map[string]any) (string, error) {
	encoded, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

var _ Installer = (*Client)(nil)
