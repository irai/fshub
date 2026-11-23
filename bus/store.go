package bus

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Store keeps small settings across restarts: the instance id, panel
// addresses and unit numbers, the chosen panel of a Pi screen.
type Store interface {
	Get(key string) (string, bool)
	Set(key, value string)
}

// MemStore is a Store in memory.
type MemStore struct {
	mu sync.Mutex
	m  map[string]string
}

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore { return &MemStore{m: map[string]string{}} }

func (s *MemStore) Get(k string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[k]
	return v, ok
}

func (s *MemStore) Set(k, v string) {
	s.mu.Lock()
	s.m[k] = v
	s.mu.Unlock()
}

// FileStore is a Store saved as a JSON file.
type FileStore struct {
	MemStore
	path string
}

// OpenFileStore loads path (missing is fine).
func OpenFileStore(path string) (*FileStore, error) {
	s := &FileStore{MemStore: MemStore{m: map[string]string{}}, path: path}
	b, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(b, &s.m); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

func (s *FileStore) Set(k, v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.m[k]; ok && old == v {
		return
	}
	s.m[k] = v
	b, err := json.MarshalIndent(s.m, "", "  ")
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(s.path), 0o755)
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, s.path)
	}
}
