package licensing

import "fmt"

// RegionMock is a local mock of the regional rights service. It reports
// region restriction conflicts for licenses without touching the derived
// content's lease, processing status or permissions.
type RegionMock struct {
	// Restricted maps licenseID -> regions where the license is not valid.
	Restricted map[string][]string
}

func NewRegionMock() *RegionMock {
	return &RegionMock{Restricted: map[string][]string{}}
}

func (m *RegionMock) Restrict(licenseID, region string) {
	m.Restricted[licenseID] = append(m.Restricted[licenseID], region)
}

// Conflict returns a conflict description when the license is restricted in
// the region.
func (m *RegionMock) Conflict(licenseID, region string) (string, bool) {
	for _, r := range m.Restricted[licenseID] {
		if r == region {
			return fmt.Sprintf("license %s restricted in region %s", licenseID, region), true
		}
	}
	return "", false
}
