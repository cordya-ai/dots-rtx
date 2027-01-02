package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/evandroreis-cordya/dots-rtx/internal/plan"
)

type Result struct {
	Status      Status `json:"status"`
	Detail      string `json:"detail,omitempty"`
	WantsReboot bool   `json:"wantsReboot,omitempty"`
}

type saved struct {
	Created  time.Time         `json:"created"`
	Remove   bool              `json:"remove,omitempty"`
	Update   bool              `json:"update,omitempty"`
	Selected []string          `json:"selected"`
	Results  map[string]Result `json:"results"`
}

// Store keeps a run on disk, so it survives a restart of the app or Windows.
type Store struct {
	mu  sync.Mutex
	dir string
	s   saved
}

func NewStore(dir string, remove bool, selected []string) *Store {
	return &Store{dir: dir, s: saved{Created: time.Now(), Remove: remove, Selected: selected, Results: map[string]Result{}}}
}

// NewStoreFor returns an empty store for a plan of any kind.
func NewStoreFor(dir string, p *plan.Plan, selected []string) *Store {
	s := NewStore(dir, p.Remove, selected)
	s.s.Update = p.Update
	return s
}

// OpenStore returns the unfinished run in dir, or nil if there is none.
func OpenStore(dir string) *Store {
	b, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return nil
	}
	st := &Store{dir: dir}
	if json.Unmarshal(b, &st.s) != nil || len(st.s.Selected) == 0 {
		return nil
	}
	if st.s.Results == nil {
		st.s.Results = map[string]Result{}
	}
	return st
}

func (s *Store) Dir() string  { return s.dir }
func (s *Store) Remove() bool { return s.s.Remove }
func (s *Store) Update() bool { return s.s.Update }

// Left counts the picked items that have no final result yet.
func (s *Store) Left() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, id := range s.s.Selected {
		if r := s.s.Results[id]; !r.Status.OK() && r.Status != NeedsYou {
			n++
		}
	}
	return n
}
func (s *Store) Selected() []string { return s.s.Selected }
func (s *Store) Created() time.Time { return s.s.Created }

func (s *Store) Result(id string) (Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.s.Results[id]
	return r, ok
}

func (s *Store) Set(id string, r Result) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.s.Results[id] = r
	return s.save()
}

// Save writes the run before anything has finished.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save()
}

func (s *Store) save() error {
	if s.dir == "" {
		return nil
	}
	b, err := json.MarshalIndent(s.s, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	f := filepath.Join(s.dir, "run.json")
	if err := os.WriteFile(f+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(f+".tmp", f)
}

// Clear forgets the run.
func (s *Store) Clear() {
	if s.dir != "" {
		os.Remove(filepath.Join(s.dir, "run.json"))
	}
}
