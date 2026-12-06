package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	mu    sync.RWMutex
	root  string
	state State
}

func NewStore(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	for _, dir := range []string{"screenshots", "archives"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			return nil, err
		}
	}
	s := &Store{root: root}
	raw, err := os.ReadFile(filepath.Join(root, "state.json"))
	if err == nil {
		if err := json.Unmarshal(raw, &s.state); err != nil {
			return nil, fmt.Errorf("read state: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

func (s *Store) View(fn func(state *State) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fn(&s.state)
}

func (s *Store) Update(fn func(state *State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.state); err != nil {
		return err
	}
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.root, "state.json"), raw, 0o644)
}

func (s *Store) WriteAsset(asset Asset, data []byte) error {
	name := filepath.Base(asset.File)
	if name == "." || name == "" || strings.Contains(name, "..") {
		return errors.New("invalid asset file name")
	}
	path := filepath.Join(s.root, "screenshots", name)
	if err := atomicWrite(path, data, 0o644); err != nil {
		return err
	}
	return s.Update(func(state *State) error {
		for i := range state.Assets {
			if state.Assets[i].ID == asset.ID {
				state.Assets[i] = asset
				return nil
			}
		}
		state.Assets = append(state.Assets, asset)
		return nil
	})
}

func (s *Store) AssetPath(assetID string) (string, Asset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, asset := range s.state.Assets {
		if asset.ID == assetID {
			return filepath.Join(s.root, "screenshots", filepath.Base(asset.File)), asset, nil
		}
	}
	return "", Asset{}, ErrNotFound
}

func (s *Store) WriteArchive(summary ArchiveSummary, archive Archive) error {
	raw, err := json.MarshalIndent(archive, "", "  ")
	if err != nil {
		return err
	}
	summary.File = filepath.Base(summary.File)
	if summary.File == "" || summary.File == "." || strings.Contains(summary.File, "..") {
		return errors.New("invalid archive file name")
	}
	path := filepath.Join(s.root, "archives", summary.File)
	if err := atomicWrite(path, raw, 0o644); err != nil {
		return err
	}
	return s.Update(func(state *State) error {
		state.Archives = append(state.Archives, summary)
		return nil
	})
}

func (s *Store) ArchivePath(summary ArchiveSummary) string {
	return filepath.Join(s.root, "archives", filepath.Base(summary.File))
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func newID(prefix string) string {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return prefix + "-" + hex.EncodeToString(buf[:])
}
