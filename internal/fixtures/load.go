package fixtures

import (
	"encoding/json"
	"fmt"
	"os"

	"schemamatrix/internal/model"
)

type Set struct {
	Contracts    model.Contracts
	Observations model.Observations
}

func Load(dir string) (Set, error) {
	var set Set
	if err := decodeFile(dir+"/contracts.json", &set.Contracts); err != nil {
		return Set{}, fmt.Errorf("load contracts: %w", err)
	}
	if err := decodeFile(dir+"/observations.json", &set.Observations); err != nil {
		return Set{}, fmt.Errorf("load observations: %w", err)
	}
	if err := validate(&set); err != nil {
		return Set{}, err
	}
	return set, nil
}

func decodeFile(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func validate(set *Set) error {
	if set.Contracts.Source.Name == "" || set.Contracts.Target.Name == "" {
		return fmt.Errorf("contracts must define source and target names")
	}
	if set.Observations.TargetContract == "" {
		return fmt.Errorf("observations must define target_contract")
	}
	if set.Observations.TargetContract != set.Contracts.Target.Name {
		return fmt.Errorf("target_contract %q does not match contract %q", set.Observations.TargetContract, set.Contracts.Target.Name)
	}
	if len(set.Observations.Observations) == 0 {
		return fmt.Errorf("observations must not be empty")
	}
	if set.Observations.MinimumSamples <= 0 {
		set.Observations.MinimumSamples = 3
	}
	for i, obs := range set.Observations.Observations {
		if obs.RequestID == "" || obs.ClientID == "" || obs.ClientVersion == "" {
			return fmt.Errorf("observation %d is missing request_id, client_id or client_version", i)
		}
		if obs.ContractVersion != set.Contracts.Source.Name && obs.ContractVersion != set.Contracts.Target.Name {
			return fmt.Errorf("observation %s has unknown contract %q", obs.RequestID, obs.ContractVersion)
		}
	}
	return nil
}
