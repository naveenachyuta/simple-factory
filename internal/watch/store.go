package watch

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Entry is what the watcher remembers about one issue.
type Entry struct {
	Slug      string    `json:"slug,omitempty"`
	Status    string    `json:"status,omitempty"`
	PRURL     string    `json:"pr_url,omitempty"`
	Attempts  int       `json:"attempts"`
	UpdatedAt time.Time `json:"updated_at"`
	// InFlight marks a launch without a recorded outcome. Attempts counts completed attempts only.
	InFlight bool `json:"in_flight,omitempty"`
	// LabeledAt is the server timestamp of the trigger label event when this run started, so
	// relabel detection compares server timestamps against each other instead of the local clock.
	LabeledAt time.Time `json:"labeled_at,omitempty"`
	// PRClosedAt is the server time the PR closed or merged. Earlier relabels are not requests.
	PRClosedAt time.Time `json:"pr_closed_at,omitzero"`
	// Problems collects what went wrong in every attempt, for the final issue comment.
	Problems []string `json:"problems,omitempty"`
}

// Store keeps Entries in one JSON file, so a restart does not start finished issues over.
type Store struct {
	path string
	mu   sync.Mutex
	data map[string]Entry
}

// OpenStore reads the file at path. A missing file is an empty store.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, data: map[string]Entry{}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, err
	}
	return s, nil
}

// Get returns the entry for an issue number and whether there is one.
func (s *Store) Get(number int) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.data[strconv.Itoa(number)]
	return e, ok
}

// Numbers lists the issue numbers in the store, lowest first.
func (s *Store) Numbers() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []int
	for k := range s.data {
		if n, err := strconv.Atoi(k); err == nil {
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

// Begin records the run before the agent starts. A restart can then recover a PR even if
// the issue has already disappeared from the list, or resume the same unfinished attempt.
func (s *Store) Begin(number int, prev Entry, slug, status string) error {
	prev.Slug, prev.Status = slug, status
	prev.InFlight = true
	prev.UpdatedAt = time.Now().UTC()
	return s.Put(number, prev)
}

// Put publishes an entry in memory only after replacing the file in one step. A failed
// checkpoint must not make a later tick think the run is safely recorded.
func (s *Store) Put(number int, e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := maps.Clone(s.data)
	next[strconv.Itoa(number)] = e
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.data = next
	return nil
}
