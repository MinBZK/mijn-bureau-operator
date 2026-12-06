// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	"slices"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	appBranding      = "branding"
	appBureaublad    = "bureaublad"
	appDocs          = "docs"
	appDrive         = "drive"
	appFind          = "find"
	appElement       = "element"
	appMeet          = "meet"
	appMessages      = "messages"
	appCalendars     = "calendars"
	appContacts      = "contacts"
	appProjects      = "projects"
	appDictaphone    = "dictaphone"
	appNextcloud     = "nextcloud"
	appConversations = "conversations"
	appOllama        = "ollama"
)

var fullApps = []string{
	appBranding,
	appBureaublad,
	appDocs,
	appDrive,
	appFind,
	appElement,
	appMeet,
	appMessages,
	appCalendars,
	appContacts,
	appProjects,
	appDictaphone,
	appNextcloud,
	appConversations,
	appOllama,
}

var collaborationApps = []string{
	appBranding,
	appBureaublad,
	appDocs,
	appDrive,
	appFind,
	appElement,
	appMeet,
	appCalendars,
	appContacts,
}

var minimalApps = []string{
	appDocs,
	appDrive,
	appBureaublad,
}

// AppsForPreset returns the app names for a preset.
func AppsForPreset(preset string) []string {
	switch preset {
	case "minimal":
		return slices.Clone(minimalApps)
	case "collaboration":
		return slices.Clone(collaborationApps)
	default:
		return slices.Clone(fullApps)
	}
}

// EnabledApps applies the preset and per-app overrides.
func EnabledApps(mb *mijnbureauv1alpha1.MijnBureau) []string {
	apps := AppsForPreset(mb.Spec.Apps.Preset)
	enabled := make(map[string]bool, len(apps))
	for _, app := range apps {
		enabled[app] = true
	}

	for app, override := range mb.Spec.Apps.Overrides {
		if override.Enabled == nil {
			continue
		}
		if *override.Enabled {
			enabled[app] = true
		} else {
			delete(enabled, app)
		}
	}

	result := make([]string, 0, len(enabled))
	for app := range enabled {
		result = append(result, app)
	}
	slices.Sort(result)
	return result
}
