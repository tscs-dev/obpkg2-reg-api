package Config

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

type ClientRule struct {
	UUIDs              []string `json:"uuids"`
	Throttle           int      `json:"throttle"`
	Notice             string   `json:"notice"`
	CanPreviewPending  bool     `json:"canPreviewPending,omitempty"`
}

var (
	devSpecMu             sync.RWMutex
	currentDevSpec        []ClientRule
	previewPendingUUIDs   map[string]bool
)

// LoadDevSpec reads and parses the devspec JSON file.
// If path is empty, the rule set is cleared silently.
func LoadDevSpec(path string) error {
	if path == "" {
		devSpecMu.Lock()
		currentDevSpec = nil
		previewPendingUUIDs = nil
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

	uuidSet := buildPreviewPendingSet(rules)

	devSpecMu.Lock()
	currentDevSpec = rules
	previewPendingUUIDs = uuidSet
	devSpecMu.Unlock()
	return nil
}

// buildPreviewPendingSet collects UUIDs from rules where CanPreviewPending is true.
// If any such rule targets "*", all users are considered preview users.
func buildPreviewPendingSet(rules []ClientRule) map[string]bool {
	set := make(map[string]bool)
	for _, r := range rules {
		if !r.CanPreviewPending {
			continue
		}
		for _, u := range r.UUIDs {
			set[u] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

// CanPreviewPending reports whether the given client UUID is allowed
// to see files that are pending validation (not yet validated, not rejected).
func CanPreviewPending(uuid string) bool {
	if uuid == "" {
		return false
	}
	devSpecMu.RLock()
	defer devSpecMu.RUnlock()
	if previewPendingUUIDs == nil {
		return false
	}
	return previewPendingUUIDs["*"] || previewPendingUUIDs[uuid]
}

// GetDevSpec returns a snapshot of the current client rules.
func GetDevSpec() []ClientRule {
	devSpecMu.RLock()
	defer devSpecMu.RUnlock()
	out := make([]ClientRule, len(currentDevSpec))
	copy(out, currentDevSpec)
	return out
}
