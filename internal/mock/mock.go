package mock

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"

	"memorytrace/internal/domain"
)

//go:embed fixtures/*.json
var fixtures embed.FS

type Fixture struct {
	Sources  []*domain.Source
	Memories []*domain.Memory
}

// Load returns a fresh copy of the deterministic local fixture. The refund
// pair is intentionally similar but conflicting; callers must not collapse it.
func Load() (Fixture, error) {
	var sources []*domain.Source
	var memories []*domain.Memory
	if err := readJSON("fixtures/sources.json", &sources); err != nil {
		return Fixture{}, err
	}
	if err := readJSON("fixtures/memories.json", &memories); err != nil {
		return Fixture{}, err
	}
	if err := validate(sources, memories); err != nil {
		return Fixture{}, err
	}
	return Fixture{Sources: sources, Memories: memories}, nil
}

func readJSON(name string, v any) error {
	raw, err := fixtures.ReadFile(name)
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return nil
}

func validate(sources []*domain.Source, memories []*domain.Memory) error {
	seenSource := map[string]bool{}
	for _, src := range sources {
		if src.ID == "" || seenSource[src.ID] {
			return fmt.Errorf("mock source id missing or duplicate: %q", src.ID)
		}
		seenSource[src.ID] = true
	}
	seenMemory := map[string]bool{}
	for _, mem := range memories {
		if mem.ID == "" || seenMemory[mem.ID] {
			return fmt.Errorf("mock memory id missing or duplicate: %q", mem.ID)
		}
		seenMemory[mem.ID] = true
		if !seenSource[mem.SourceID] {
			return fmt.Errorf("mock memory %s references unknown source %s", mem.ID, mem.SourceID)
		}
		if len(mem.Keywords) == 0 {
			return fmt.Errorf("mock memory %s has no keywords", mem.ID)
		}
	}
	sort.Slice(memories, func(i, j int) bool { return memories[i].ID < memories[j].ID })
	return nil
}
