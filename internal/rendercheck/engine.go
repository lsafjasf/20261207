package rendercheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalid  = errors.New("invalid request")
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

type Engine struct {
	mu    sync.RWMutex
	store *Store
	state State
	now   func() time.Time
}

type CreateRunRequest struct {
	DeviceID     string        `json:"deviceId"`
	Caller       string        `json:"caller"`
	Observations []Observation `json:"observations"`
}

type RunOutcome struct {
	Run             Run      `json:"run"`
	Results         []Result `json:"results"`
	PreservedManual []string `json:"preservedManualResults,omitempty"`
}

type SyncOutcome struct {
	Device  Device   `json:"device"`
	Runs    []Run    `json:"runs"`
	Results []Result `json:"results"`
}

type ConfirmRequest struct {
	Caller   string `json:"caller"`
	Decision string `json:"decision"`
	Note     string `json:"note,omitempty"`
}

type ConfigChangeRequest struct {
	Field  string          `json:"field"`
	Value  json.RawMessage `json:"value"`
	Caller string          `json:"caller"`
}

func NewEngine(dataDir string) (*Engine, error) {
	store, err := NewStore(dataDir)
	if err != nil {
		return nil, err
	}
	engine := &Engine{
		store: store,
		now:   time.Now,
	}
	state, err := store.LoadState()
	if errors.Is(err, fs.ErrNotExist) {
		engine.state = seedState(engine.now())
		if err := store.SaveState(engine.state); err != nil {
			return nil, err
		}
		return engine, nil
	}
	if err != nil {
		return nil, err
	}
	if state.SchemaVersion == 0 {
		state.SchemaVersion = stateSchemaVersion
	}
	if state.SchemaVersion != stateSchemaVersion {
		return nil, fmt.Errorf("unsupported state schema %d", state.SchemaVersion)
	}
	normalizeState(state)
	engine.state = *state
	return engine, nil
}

func normalizeState(state *State) {
	if state.NextRunNumber < 1 {
		state.NextRunNumber = 1
	}
	if state.Devices == nil {
		state.Devices = []Device{}
	}
	if state.Components == nil {
		state.Components = []Component{}
	}
	if state.Runs == nil {
		state.Runs = []Run{}
	}
	if state.Results == nil {
		state.Results = []Result{}
	}
	if state.Recalculations == nil {
		state.Recalculations = []Recalculation{}
	}
}

func (e *Engine) State() State {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return cloneState(e.state)
}

func (e *Engine) Snapshots() ([]SnapshotSummary, error) {
	return e.store.ListSnapshots()
}

func (e *Engine) Snapshot(id string) ([]byte, error) {
	raw, err := e.store.ReadSnapshot(id)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return raw, err
}

func (e *Engine) saveStateLocked(state State) error {
	if err := e.store.SaveState(state); err != nil {
		return err
	}
	e.state = state
	return nil
}

func cloneState(state State) State {
	raw, err := json.Marshal(state)
	if err != nil {
		return State{}
	}
	var clone State
	if err := json.Unmarshal(raw, &clone); err != nil {
		return State{}
	}
	normalizeState(&clone)
	return clone
}

func (e *Engine) deviceIndex(state *State, id string) int {
	for index := range state.Devices {
		if state.Devices[index].ID == id {
			return index
		}
	}
	return -1
}

func (e *Engine) componentIndex(state *State, id string) int {
	for index := range state.Components {
		if state.Components[index].ID == id {
			return index
		}
	}
	return -1
}

func findResultIndex(state *State, deviceID, componentID string) int {
	for index := range state.Results {
		item := state.Results[index]
		if item.DeviceID == deviceID && item.ComponentID == componentID {
			return index
		}
	}
	return -1
}

func resultsForRun(state *State, run Run) []Result {
	if len(run.ResultIDs) == 0 {
		return []Result{}
	}
	wanted := make(map[string]struct{}, len(run.ResultIDs))
	for _, id := range run.ResultIDs {
		wanted[id] = struct{}{}
	}
	out := make([]Result, 0, len(run.ResultIDs))
	for _, result := range state.Results {
		if _, ok := wanted[result.ID]; ok {
			out = append(out, result)
		}
	}
	return out
}

func sortedPendingRuns(state *State, deviceID string) []int {
	indexes := make([]int, 0)
	for index, run := range state.Runs {
		if run.DeviceID == deviceID && run.Status == RunPendingMerge {
			indexes = append(indexes, index)
		}
	}
	sort.Slice(indexes, func(i, j int) bool {
		return state.Runs[indexes[i]].Number < state.Runs[indexes[j]].Number
	})
	return indexes
}

func cleanCaller(caller string) (string, error) {
	caller = strings.TrimSpace(caller)
	if caller == "" {
		return "", fmt.Errorf("%w: caller is required", ErrInvalid)
	}
	if len(caller) > 200 {
		return "", fmt.Errorf("%w: caller is too long", ErrInvalid)
	}
	return caller, nil
}
