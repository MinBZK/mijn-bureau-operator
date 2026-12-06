// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

// Package charts loads the chart bundle embedded in the operator image.
package charts

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"helm.sh/helm/v4/pkg/chart/loader"
	chartv2 "helm.sh/helm/v4/pkg/chart/v2"
)

//go:embed bundle
var bundleFS embed.FS

const bundleRoot = "bundle"

// Bundle is the set of charts embedded in the operator.
type Bundle struct {
	charts map[string]*chartv2.Chart
}

// Load reads the embedded chart bundle.
func Load() (*Bundle, error) {
	entries, err := fs.ReadDir(bundleFS, bundleRoot)
	if err != nil {
		return nil, fmt.Errorf("read chart bundle: %w", err)
	}

	bundle := &Bundle{charts: make(map[string]*chartv2.Chart)}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".tgz") {
			continue
		}

		data, err := bundleFS.ReadFile(path.Join(bundleRoot, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read chart %s: %w", entry.Name(), err)
		}

		loaded, err := loader.LoadArchive(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("load chart %s: %w", entry.Name(), err)
		}

		chart, ok := loaded.(*chartv2.Chart)
		if !ok {
			return nil, fmt.Errorf("chart %s is not a Helm v2 chart", entry.Name())
		}
		bundle.charts[chart.Metadata.Name] = chart
	}

	if len(bundle.charts) == 0 {
		return nil, fmt.Errorf("chart bundle is empty; run `make charts` before building")
	}
	return bundle, nil
}

// Get returns a chart by name.
func (b *Bundle) Get(name string) (*chartv2.Chart, error) {
	chart, ok := b.charts[name]
	if !ok {
		return nil, fmt.Errorf("chart %q is not in the embedded bundle", name)
	}
	return chart, nil
}

// Names returns the chart names in the bundle.
func (b *Bundle) Names() []string {
	names := make([]string, 0, len(b.charts))
	for name := range b.charts {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
