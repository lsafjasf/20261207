package rendercheck

import "time"

const stateSchemaVersion = 1

func seedState(now time.Time) State {
	expected := RenderConfig{
		Viewport: Viewport{Width: 1440, Height: 900, DevicePixelRatio: 1},
		Font: Font{
			Family:     "Inter",
			Size:       16,
			Weight:     400,
			LineHeight: 24,
		},
		Features: Features{
			"promo_banner": true,
			"dense_grid":   false,
			"legal_links":  true,
		},
	}
	desktop := Device{
		ID:        "desktop-1",
		Name:      "Desktop Chrome",
		Platform:  "desktop",
		Online:    true,
		Config:    expected,
		UpdatedAt: now.UTC(),
	}
	mobile := Device{
		ID:       "mobile-1",
		Name:     "Mobile Safari",
		Platform: "mobile",
		Online:   false,
		Config: RenderConfig{
			Viewport: Viewport{Width: 390, Height: 844, DevicePixelRatio: 3},
			Font: Font{
				Family:     "Roboto",
				Size:       14,
				Weight:     400,
				LineHeight: 20,
			},
			Features: Features{
				"promo_banner": false,
				"dense_grid":   false,
				"legal_links":  false,
			},
		},
		UpdatedAt: now.UTC(),
	}
	return State{
		SchemaVersion: stateSchemaVersion,
		Expected:      expected,
		Devices:       []Device{desktop, mobile},
		Components: []Component{
			{
				ID:        "hero-banner",
				Name:      "Hero banner",
				DependsOn: []string{"viewport", "font", "features.promo_banner"},
				Revision:  1,
			},
			{
				ID:        "product-grid",
				Name:      "Product grid",
				DependsOn: []string{"viewport", "features.dense_grid"},
				Revision:  1,
			},
			{
				ID:        "footer",
				Name:      "Footer",
				DependsOn: []string{"font", "features.legal_links"},
				Revision:  1,
			},
		},
		Runs:           []Run{},
		Results:        []Result{},
		Recalculations: []Recalculation{},
		NextRunNumber:  1,
	}
}
