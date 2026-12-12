package Config

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

type ClientRule struct {
	UUIDs    []string `json:"uuids"`
	Throttle int      `json:"throttle"`
	Notice   string   `json:"notice"`
}

var (
	devSpecMu      sync.RWMutex
	currentDevSpec []ClientRule
)

// LoadDevSpec reads and parses the devspec JSON file.
// If path is empty, the rule set is cleared silently.
func LoadDevSpec(path string) error {
	if path == "" {
		devSpecMu.Lock()
		currentDevSpec = nil
		devSpecMu.Unlock()
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("devspec: read %s: %w", path, err)
	}

	var rules []ClientRule
	if err := json.Unmarshal(data, &rules); err != nil {
		return fmt.Errorf("devspec: parse %s: %w", path, err)
	}

	devSpecMu.Lock()
	currentDevSpec = rules
	devSpecMu.Unlock()
	return nil
}

// GetDevSpec returns a snapshot of the current client rules.
func GetDevSpec() []ClientRule {
	devSpecMu.RLock()
	defer devSpecMu.RUnlock()
	out := make([]ClientRule, len(currentDevSpec))
	copy(out, currentDevSpec)
	return out
}
