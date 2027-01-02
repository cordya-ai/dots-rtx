package engine

import (
	"sync"
	"time"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

// Simulated pretends to install, so the interface can be tried anywhere.
type Simulated struct {
	Tick time.Duration

	mu        sync.Mutex
	installed map[string]string
}

func NewSimulated(tick time.Duration, installed ...string) *Simulated {
	s := &Simulated{Tick: tick, installed: map[string]string{}}
	for _, id := range installed {
		s.installed[id] = "1.0"
	}
	return s
}

func (s *Simulated) Elevated() bool { return true }

func (s *Simulated) Scan(c *catalog.Catalog, progress Progress) (map[string]string, []string) {
	parts := []string{"winget", "windows", "ubuntu", "pip", "npm", "cargo"}
	for i := range parts {
		if progress != nil {
			var left []string
			for _, p := range parts[i:] {
				left = append(left, scanLabel(p))
			}
			progress(i, len(parts), left)
		}
		time.Sleep(4 * s.Tick)
	}
	if progress != nil {
		progress(len(parts), len(parts), nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for id, v := range s.installed {
		if c.Get(id) != nil {
			out[id] = v
		}
	}
	return out, nil
}

// Updates offers a newer version of everything that started out installed.
func (s *Simulated) Updates(c *catalog.Catalog, installed map[string]string, progress Progress) (map[string]string, []string) {
	parts := []string{"winget", "cargo", "ubuntu"}
	for i := range parts {
		if progress != nil {
			var left []string
			for _, p := range parts[i:] {
				left = append(left, scanLabel(p))
			}
			progress(i, len(parts), left)
		}
		time.Sleep(8 * s.Tick)
	}
	out := map[string]string{}
	for id, v := range installed {
		if it := c.Get(id); v == "1.0" && it != nil && len(it.UpdateSteps()) > 0 {
			out[id] = "1.1"
		}
	}
	return out, nil
}

func (s *Simulated) Step(j *Job, st catalog.Step) error {
	seed := 0
	for _, c := range j.Item.ID {
		seed = seed*31 + int(c)
	}
	seed &= 0xffff
	if st.Type == "builtin" && st.Name == "driver-check" {
		return &stop{Already, ""}
	}
	j.Logf("Simulated %s step", st.Type)
	total := int64(20+seed%400) << 20
	for i := int64(0); i <= 20 && !j.Remove; i++ {
		j.Bytes(total*i/20, total)
		if err := j.sleep(s.Tick); err != nil {
			return err
		}
	}
	j.Report(Installing, -1)
	for i := 0; i < 10; i++ { // like a real installer, this part does not stop
		if j.get().force {
			return ErrCanceled
		}
		time.Sleep(s.Tick)
	}
	if seed%29 == 0 {
		return stopf(Failed, "simulated failure")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if j.Remove {
		delete(s.installed, j.Item.ID)
	} else {
		s.installed[j.Item.ID] = "1.1"
	}
	return nil
}
