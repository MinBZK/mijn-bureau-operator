// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

// Package helm installs embedded charts with the Helm SDK.
package helm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"helm.sh/helm/v4/pkg/action"
	"helm.sh/helm/v4/pkg/cli"
	"helm.sh/helm/v4/pkg/kube"
	"helm.sh/helm/v4/pkg/storage/driver"

	"github.com/MinBZK/mijn-bureau-operator/internal/charts"
)

// Installer installs and upgrades chart releases.
type Installer interface {
	InstallOrUpgrade(ctx context.Context, namespace, releaseName, chartName string, values map[string]any) error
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

// InstallOrUpgrade installs a chart or upgrades an existing release.
func (c *Client) InstallOrUpgrade(ctx context.Context, namespace, releaseName, chartName string, values map[string]any) error {
	chart, err := c.bundle.Get(chartName)
	if err != nil {
		return err
	}

	settings := cli.New()
	settings.SetNamespace(namespace)

	cfg := action.NewConfiguration()
	if err := cfg.Init(settings.RESTClientGetter(), namespace, "secret"); err != nil {
		return fmt.Errorf("init helm configuration for %s/%s: %w", namespace, releaseName, err)
	}

	history := action.NewHistory(cfg)
	releases, err := history.Run(releaseName)
	if err != nil && !errors.Is(err, driver.ErrReleaseNotFound) {
		return fmt.Errorf("get helm history for %s/%s: %w", namespace, releaseName, err)
	}

	if len(releases) == 0 {
		install := action.NewInstall(cfg)
		install.Namespace = namespace
		install.ReleaseName = releaseName
		install.CreateNamespace = false
		install.ServerSideApply = true
		// The CNPG Cluster custom resource is not a standard workload. Wait for
		// Helm hook Jobs (migrations, bucket setup, key generation) instead of
		// blocking on CR readiness.
		install.WaitStrategy = kube.HookOnlyStrategy
		install.WaitForJobs = true
		install.Timeout = c.timeout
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
	if _, err := upgrade.RunWithContext(ctx, releaseName, chart, values); err != nil {
		return fmt.Errorf("upgrade %s/%s: %w", namespace, releaseName, err)
	}
	return nil
}

var _ Installer = (*Client)(nil)
