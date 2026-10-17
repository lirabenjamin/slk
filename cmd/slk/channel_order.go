package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// channelOrderFile is the manual sidebar order state file, under xdgData().
const channelOrderFile = "channel_order.json"

// channelOrderStore holds the manual sidebar channel order set with
// alt+j / alt+k: team ID -> section key -> channel IDs (top first). It
// lives in its own JSON file so config.toml is never rewritten for it.
// Load serves from memory; Save updates memory and rewrites the file.
type channelOrderStore struct {
	path string
	mu   sync.Mutex
	data map[string]map[string][]string
}

// loadChannelOrderStore reads path. A missing or unreadable file yields
// an empty store (logged when unreadable); the next Save recreates it.
func loadChannelOrderStore(path string) *channelOrderStore {
	s := &channelOrderStore{path: path, data: map[string]map[string][]string{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("channel order: read %s: %v", path, err)
		}
		return s
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		log.Printf("channel order: parse %s: %v", path, err)
		s.data = map[string]map[string][]string{}
	}
	if s.data == nil {
		s.data = map[string]map[string][]string{}
	}
	return s
}

// Load returns a copy of teamID's saved order, or nil.
func (s *channelOrderStore) Load(teamID string) map[string][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.data[teamID]
	if len(src) == 0 {
		return nil
	}
	out := make(map[string][]string, len(src))
	for k, ids := range src {
		out[k] = append([]string(nil), ids...)
	}
	return out
}

// Save replaces teamID's order (an empty map removes it) and persists
// the whole store. Errors are logged; the in-memory copy stays current.
func (s *channelOrderStore) Save(teamID string, order map[string][]string) {
	if teamID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(order) == 0 {
		delete(s.data, teamID)
	} else {
		cp := make(map[string][]string, len(order))
		for k, ids := range order {
			cp[k] = append([]string(nil), ids...)
		}
		s.data[teamID] = cp
	}
	if err := s.writeLocked(); err != nil {
		log.Printf("channel order: write %s: %v", s.path, err)
	}
}

func (s *channelOrderStore) writeLocked() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".channel_order-*.json.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
