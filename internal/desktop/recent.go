package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const recentLimit = 40

type RecentItem struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	OpenedAt int64  `json:"openedAt"`
}

type history struct {
	mu   sync.Mutex
	path string
}

func newHistory() (*history, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return &history{path: filepath.Join(config, "SenluoEditor", "recent.json")}, nil
}

func (h *history) list() ([]RecentItem, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.read()
}

func (h *history) read() ([]RecentItem, error) {
	items := []RecentItem{}
	data, err := os.ReadFile(h.path)
	if errors.Is(err, os.ErrNotExist) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (h *history) remember(item RecentItem) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	items, err := h.read()
	if err != nil {
		return err
	}
	updated := []RecentItem{item}
	for _, previous := range items {
		if !strings.EqualFold(previous.Path, item.Path) || previous.Kind != item.Kind {
			updated = append(updated, previous)
		}
		if len(updated) == recentLimit {
			break
		}
	}

	directory := filepath.Dir(h.path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, "recent-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if err := errors.Join(json.NewEncoder(temporary).Encode(updated), temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), h.path)
}
