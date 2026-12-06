package rendercheck

import (
	"errors"
	"fmt"
	"io/fs"
	"time"
)

type DeviceActionRequest struct {
	Caller string `json:"caller"`
}

func (e *Engine) CreateRun(request CreateRunRequest) (RunOutcome, error) {
	caller, err := cleanCaller(request.Caller)
	if err != nil {
		return RunOutcome{}, err
	}
	if len(request.Observations) == 0 {
		return RunOutcome{}, fmt.Errorf("%w: at least one observation is required", ErrInvalid)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	next := cloneState(e.state)
	deviceIndex := e.deviceIndex(&next, request.DeviceID)
	if deviceIndex < 0 {
		return RunOutcome{}, fmt.Errorf("%w: device %q", ErrNotFound, request.DeviceID)
	}
	seen := make(map[string]struct{}, len(request.Observations))
	for _, observation := range request.Observations {
		if e.componentIndex(&next, observation.ComponentID) < 0 {
			return RunOutcome{}, fmt.Errorf("%w: component %q", ErrNotFound, observation.ComponentID)
		}
		if _, duplicate := seen[observation.ComponentID]; duplicate {
			return RunOutcome{}, fmt.Errorf("%w: duplicate component %q", ErrInvalid, observation.ComponentID)
		}
		seen[observation.ComponentID] = struct{}{}
	}

	number := next.NextRunNumber
	if number < 1 {
		number = 1
	}
	next.NextRunNumber = number + 1
	now := e.now().UTC()
	run := Run{
		ID:           fmt.Sprintf("run-%06d", number),
		Number:       number,
		DeviceID:     request.DeviceID,
		Caller:       caller,
		Status:       RunPendingMerge,
		Observations: append([]Observation(nil), request.Observations...),
		ResultIDs:    []string{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	next.Runs = append(next.Runs, run)
	runIndex := len(next.Runs) - 1

	preserved := []string{}
	if next.Devices[deviceIndex].Online {
		var processErr error
		preserved, processErr = e.processRunLocked(&next, runIndex, now)
		if processErr != nil {
			return RunOutcome{}, processErr
		}
	}
	if err := e.saveStateLocked(next); err != nil {
		return RunOutcome{}, err
	}
	return RunOutcome{
		Run:             e.state.Runs[runIndex],
		Results:         resultsForRun(&e.state, e.state.Runs[runIndex]),
		PreservedManual: preserved,
	}, nil
}

func (e *Engine) processRunLocked(state *State, runIndex int, now time.Time) ([]string, error) {
	run := &state.Runs[runIndex]
	deviceIndex := e.deviceIndex(state, run.DeviceID)
	if deviceIndex < 0 {
		return nil, fmt.Errorf("%w: device %q", ErrNotFound, run.DeviceID)
	}
	device := state.Devices[deviceIndex]
	preserved := []string{}
	run.ResultIDs = []string{}

	for _, observation := range run.Observations {
		componentIndex := e.componentIndex(state, observation.ComponentID)
		if componentIndex < 0 {
			return nil, fmt.Errorf("%w: component %q", ErrNotFound, observation.ComponentID)
		}
		component := state.Components[componentIndex]
		actual := MergeConfig(device.Config, observation.Patch)
		resultIndex := findResultIndex(state, device.ID, component.ID)
		if resultIndex >= 0 && state.Results[resultIndex].Confirmed != nil {
			preserved = append(preserved, state.Results[resultIndex].ID)
			run.ResultIDs = append(run.ResultIDs, state.Results[resultIndex].ID)
			continue
		}

		nowResult := Result{
			ID:          fmt.Sprintf("res-%06d-%s-%s", run.Number, component.ID, device.ID),
			RunID:       run.ID,
			RunNumber:   run.Number,
			ComponentID: component.ID,
			DeviceID:    device.ID,
			Caller:      run.Caller,
			Actual:      actual,
			Expected:    state.Expected,
			Revision:    component.Revision,
			UpdatedAt:   now,
		}
		if resultIndex >= 0 {
			nowResult.ID = state.Results[resultIndex].ID
			nowResult.SnapshotIDs = append([]string(nil), state.Results[resultIndex].SnapshotIDs...)
			state.Results[resultIndex] = nowResult
		} else {
			state.Results = append(state.Results, nowResult)
			resultIndex = len(state.Results) - 1
		}

		result := &state.Results[resultIndex]
		result.Differences = CompareConfigs(result.Expected, result.Actual)
		if len(result.Differences) == 0 {
			result.Status = ResultMatch
		} else {
			result.Status = ResultAnomaly
			snapshotID, err := e.persistSnapshotLocked(state, result)
			if err != nil {
				return nil, err
			}
			result.SnapshotIDs = appendUnique(result.SnapshotIDs, snapshotID)
		}
		run.ResultIDs = append(run.ResultIDs, result.ID)
	}
	run.Status = RunMerged
	run.UpdatedAt = now
	return preserved, nil
}

func (e *Engine) SetDeviceOffline(deviceID string, request DeviceActionRequest) (Device, error) {
	caller, err := cleanCaller(request.Caller)
	if err != nil {
		return Device{}, err
	}
	_ = caller
	e.mu.Lock()
	defer e.mu.Unlock()
	next := cloneState(e.state)
	index := e.deviceIndex(&next, deviceID)
	if index < 0 {
		return Device{}, fmt.Errorf("%w: device %q", ErrNotFound, deviceID)
	}
	next.Devices[index].Online = false
	next.Devices[index].UpdatedAt = e.now().UTC()
	if err := e.saveStateLocked(next); err != nil {
		return Device{}, err
	}
	return e.state.Devices[index], nil
}

func (e *Engine) SyncDevice(deviceID string, request DeviceActionRequest) (SyncOutcome, error) {
	caller, err := cleanCaller(request.Caller)
	if err != nil {
		return SyncOutcome{}, err
	}
	_ = caller
	e.mu.Lock()
	defer e.mu.Unlock()
	next := cloneState(e.state)
	deviceIndex := e.deviceIndex(&next, deviceID)
	if deviceIndex < 0 {
		return SyncOutcome{}, fmt.Errorf("%w: device %q", ErrNotFound, deviceID)
	}
	now := e.now().UTC()
	next.Devices[deviceIndex].Online = true
	next.Devices[deviceIndex].UpdatedAt = now

	pendingIndexes := sortedPendingRuns(&next, deviceID)
	results := []Result{}
	for _, runIndex := range pendingIndexes {
		if _, err := e.processRunLocked(&next, runIndex, now); err != nil {
			return SyncOutcome{}, err
		}
		results = append(results, resultsForRun(&next, next.Runs[runIndex])...)
	}
	if err := e.saveStateLocked(next); err != nil {
		return SyncOutcome{}, err
	}
	runs := make([]Run, 0, len(pendingIndexes))
	for _, index := range pendingIndexes {
		runs = append(runs, e.state.Runs[index])
	}
	return SyncOutcome{Device: e.state.Devices[deviceIndex], Runs: runs, Results: results}, nil
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func ignoreSnapshotCollision(err error) error {
	if errors.Is(err, ErrSnapshotExists) || errors.Is(err, fs.ErrExist) {
		return nil
	}
	return err
}
