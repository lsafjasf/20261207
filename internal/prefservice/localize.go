package prefservice

import (
	"time"
)

// LocalizedView renders the resolved preferences using regional
// expression differences loaded from the local mock.
type LocalizedView struct {
	UserID     string `json:"userId"`
	Region     string `json:"region"`
	Language   string `json:"language"`
	Timezone   string `json:"timezone"`
	Salutation string `json:"salutation"`
	Greeting   string `json:"greeting"`
	Now        string `json:"now"`
}

// Localize combines the three resolved preferences with the mock
// expression for the region derived from the language value.
func (s *Service) Localize(userID, regionHint string, resolutions map[Kind]Resolution) LocalizedView {
	view := LocalizedView{UserID: userID, Region: regionHint}
	if resolution, ok := resolutions[KindLanguage]; ok && resolution.Selected != nil {
		view.Language = resolution.Selected.Value
	}
	if resolution, ok := resolutions[KindTimezone]; ok && resolution.Selected != nil {
		view.Timezone = resolution.Selected.Value
	}
	if resolution, ok := resolutions[KindSalutation]; ok && resolution.Selected != nil {
		view.Salutation = resolution.Selected.Value
	}

	regionName := regionHint
	if regionName == "" {
		regionName = view.Language
	}
	if expression, ok := s.Regions.Lookup(regionName); ok {
		if view.Language == "" {
			view.Language = expression.Language
		}
		if view.Salutation == "" {
			view.Salutation = expression.Salutation
		}
		view.Greeting = expression.Greeting
		if view.Timezone != "" {
			if loc, err := time.LoadLocation(view.Timezone); err == nil {
				view.Now = s.Now().In(loc).Format(expression.DateFormat)
			}
		}
	}
	return view
}
