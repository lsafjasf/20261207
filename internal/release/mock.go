package release

import "time"

func MockCatalog(now time.Time) Catalog {
	tenants := []Tenant{
		{
			ID:          "acme",
			Name:        "Acme Industries",
			Version:     "1.7.0",
			Features:    map[string]bool{"beta_reports": true, "sso": true},
			Permissions: []string{"admin:sso", "releases:read", "reports:read"},
			Revision:    1,
			UpdatedAt:   now,
		},
		{
			ID:          "globex",
			Name:        "Globex",
			Version:     "1.4.0",
			Features:    map[string]bool{"beta_reports": false, "sso": true},
			Permissions: []string{"releases:read", "reports:read"},
			Revision:    1,
			UpdatedAt:   now,
		},
		{
			ID:          "initech",
			Name:        "Initech",
			Version:     "2.0.0",
			Features:    map[string]bool{"sso": true},
			Permissions: []string{"billing:read", "releases:read"},
			Revision:    1,
			UpdatedAt:   now,
		},
	}

	diffs := []DiffEntry{
		{
			ID:         "diff-0001",
			Version:    "1.0.0",
			Title:      "Faster workspace loading",
			Summary:    "Workspaces now open with cached metadata.",
			Details:    "Large workspaces load without blocking the first render.",
			ChangeType: "improvement",
			Order:      10,
		},
		{
			ID:                  "diff-0002",
			Version:             "1.2.0",
			Title:               "Saved report filters",
			Summary:             "Report filters can be saved and reused.",
			ChangeType:          "feature",
			RequiredPermissions: []string{"reports:read"},
			Order:               20,
		},
		{
			ID:                  "diff-0003",
			Version:             "1.4.0",
			Title:               "SSO administration controls",
			Summary:             "Tenant administrators can rotate SSO metadata.",
			ChangeType:          "feature",
			RequiredFeatures:    []string{"sso"},
			RequiredPermissions: []string{"admin:sso"},
			Order:               30,
		},
		{
			ID:                  "diff-0004",
			Version:             "1.4.0",
			Title:               "Beta report presets",
			Summary:             "Opt-in presets for recurrent reports.",
			Details:             "Enable beta reports before using presets. Presets can be shared within a workspace.",
			ChangeType:          "feature",
			RequiredFeatures:    []string{"beta_reports"},
			RequiredPermissions: []string{"reports:read"},
			Order:               40,
		},
		{
			ID:         "diff-0005",
			Version:    "1.5.0",
			Title:      "Breaking change: legacy export endpoint",
			Summary:    "The legacy export endpoint is disabled for versions after 1.7.0.",
			ChangeType: "breaking",
			MaxVersion: "1.7.0",
			Order:      70,
		},
		{
			ID:                  "diff-0006",
			Version:             "1.6.0",
			Title:               "Acme audit export",
			Summary:             "Acme can export audit events to its compliance bucket.",
			ChangeType:          "feature",
			TenantIDs:           []string{"acme"},
			RequiredPermissions: []string{"releases:read"},
			Order:               50,
		},
		{
			ID:         "diff-0007",
			Version:    "1.7.0",
			Title:      "Release note previews",
			Summary:    "Release notes can be reviewed item by item before sending.",
			ChangeType: "feature",
			Order:      60,
		},
		{
			ID:                  "diff-0008",
			Version:             "2.0.0",
			Title:               "Billing usage statements",
			Summary:             "Usage statements are available in the billing console.",
			ChangeType:          "feature",
			RequiredPermissions: []string{"billing:read"},
			Order:               80,
		},
	}

	return Catalog{Tenants: tenants, Diffs: diffs}
}
