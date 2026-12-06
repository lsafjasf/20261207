package rendercheck

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

func (e *Engine) persistSnapshotLocked(state *State, result *Result) (string, error) {
	deviceIndex := e.deviceIndex(state, result.DeviceID)
	if deviceIndex < 0 {
		return "", fmt.Errorf("%w: device %q", ErrNotFound, result.DeviceID)
	}
	componentIndex := e.componentIndex(state, result.ComponentID)
	if componentIndex < 0 {
		return "", fmt.Errorf("%w: component %q", ErrNotFound, result.ComponentID)
	}
	device := state.Devices[deviceIndex]
	component := state.Components[componentIndex]
	now := e.now().UTC()
	id := fmt.Sprintf("snap-%06d-%s-%s-r%d",
		result.RunNumber,
		safeSnapshotPart(component.ID),
		safeSnapshotPart(device.ID),
		result.Revision,
	)
	capturedAt := result.UpdatedAt
	source := SnapshotSource{
		Kind:       "device_report",
		DeviceID:   device.ID,
		DeviceName: device.Name,
		Platform:   device.Platform,
		Caller:     result.Caller,
		RunID:      result.RunID,
		RunNumber:  result.RunNumber,
		CapturedAt: capturedAt.Format(time.RFC3339),
		MockPage:   mockPageURL(device, component.ID, result.RunNumber),
	}
	snapshot := Snapshot{
		SchemaVersion:  1,
		Kind:           "render-config-anomaly",
		ID:             id,
		RunID:          result.RunID,
		RunNumber:      result.RunNumber,
		ComponentID:    component.ID,
		ComponentName:  component.Name,
		DeviceID:       device.ID,
		DeviceConfig:   device.Config,
		ActualConfig:   result.Actual,
		ExpectedConfig: result.Expected,
		Differences:    append([]Difference(nil), result.Differences...),
		Source:         source,
		IssueScreenshot: IssueScreenshot{
			URL:         screenshotURL(device, component.ID, result.RunNumber, result.Revision),
			ContentType: "image/png",
			Alt:         fmt.Sprintf("%s on %s", component.Name, device.Name),
		},
		Render: RenderEvidence{
			ExpectedHash: ConfigHash(component.ID, result.Expected),
			ActualHash:   ConfigHash(component.ID, result.Actual),
		},
		Revision:  result.Revision,
		CreatedAt: now,
	}
	if err := e.store.SaveSnapshot(snapshot); err != nil {
		if err := ignoreSnapshotCollision(err); err != nil {
			return "", err
		}
	}
	return id, nil
}

func mockPageURL(device Device, componentID string, runNumber int) string {
	values := url.Values{}
	values.Set("device", device.ID)
	values.Set("component", componentID)
	values.Set("run", fmt.Sprintf("%d", runNumber))
	return fmt.Sprintf("/mock/%s?%s", url.PathEscape(device.Platform), values.Encode())
}

func screenshotURL(device Device, componentID string, runNumber, revision int) string {
	values := url.Values{}
	values.Set("run", fmt.Sprintf("%d", runNumber))
	values.Set("revision", fmt.Sprintf("%d", revision))
	return fmt.Sprintf(
		"/mock/screenshots/%s/%s.png?%s",
		url.PathEscape(device.ID),
		url.PathEscape(componentID),
		values.Encode(),
	)
}

func safeSnapshotPart(value string) string {
	value = strings.TrimSpace(value)
	value = strings.NewReplacer("/", "-", "\\", "-", " ", "-").Replace(value)
	if value == "" {
		return "unknown"
	}
	return value
}
