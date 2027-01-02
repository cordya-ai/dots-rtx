// Package plan turns a selection into an ordered list of installs, updates or
// removals.
package plan

import (
	"fmt"
	"slices"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

// Phases run strictly one after the other: every native ARM64 application
// first, then the emulated ones, then those nobody has verified.
var Phases = []catalog.Arch{catalog.Native, catalog.Emulated, catalog.Unverified}

type Entry struct {
	Item  *catalog.Item
	Added bool // pulled in because something selected needs it
}

type Plan struct {
	Remove  bool
	Update  bool
	Entries []Entry
	Manual  []*catalog.Item // pages to open at the end; nothing runs for these
}

// Build adds the prerequisites that are not installed yet and orders
// everything.
func Build(c *catalog.Catalog, selected, installed map[string]bool) (*Plan, error) {
	want := map[string]bool{}
	var add func(id string)
	add = func(id string) {
		if want[id] {
			return
		}
		want[id] = true
		for _, n := range c.Get(id).Needs {
			if !installed[n] {
				add(n)
			}
		}
	}
	for id, on := range selected {
		if on && c.Get(id) != nil {
			add(id)
		}
	}

	p := &Plan{}
	state := map[string]int{} // 1 visiting, 2 placed
	var place func(it *catalog.Item, phase catalog.Arch) error
	place = func(it *catalog.Item, phase catalog.Arch) error {
		switch state[it.ID] {
		case 2:
			return nil
		case 1:
			return fmt.Errorf("circular prerequisites at %s", it.Name)
		}
		if it.Arch != phase {
			return fmt.Errorf("an item in the %s phase needs %s, which is %s", phase, it.Name, it.Arch)
		}
		state[it.ID] = 1
		for _, id := range it.Needs {
			if !want[id] {
				continue
			}
			if err := place(c.Get(id), phase); err != nil {
				return err
			}
		}
		for _, id := range it.After {
			if d := c.Get(id); want[id] && d.Arch == phase {
				if err := place(d, phase); err != nil {
					return err
				}
			}
		}
		state[it.ID] = 2
		if it.Manual() {
			p.Manual = append(p.Manual, it)
		} else {
			p.Entries = append(p.Entries, Entry{Item: it, Added: !selected[it.ID]})
		}
		return nil
	}
	for _, phase := range Phases {
		for _, it := range c.Items {
			if want[it.ID] && it.Arch == phase {
				if err := place(it, phase); err != nil {
					return nil, err
				}
			}
		}
	}
	return p, nil
}

// BuildUpdate orders updates like installs: native first. Nothing is added,
// because everything in it is installed already.
func BuildUpdate(c *catalog.Catalog, selected map[string]bool) *Plan {
	p := &Plan{Update: true}
	for _, phase := range Phases {
		for _, it := range c.Items {
			if selected[it.ID] && it.Arch == phase && len(it.UpdateSteps()) > 0 {
				p.Entries = append(p.Entries, Entry{Item: it})
			}
		}
	}
	return p
}

// BuildRemoval orders removals so that nothing loses what it needs before it
// is removed itself. Items that this app does not remove are left out.
func BuildRemoval(c *catalog.Catalog, selected map[string]bool) *Plan {
	p := &Plan{Remove: true}
	placed := map[string]bool{}
	var place func(it *catalog.Item)
	place = func(it *catalog.Item) {
		if placed[it.ID] || !selected[it.ID] || len(it.Remove) == 0 {
			return
		}
		placed[it.ID] = true
		for _, d := range c.Items {
			if slices.Contains(d.Needs, it.ID) {
				place(d)
			}
		}
		p.Entries = append(p.Entries, Entry{Item: it})
	}
	for _, it := range c.Items {
		place(it)
	}
	return p
}

// Dependents lists the installed items outside selected that stop working, or
// cannot be updated, once selected is gone.
func Dependents(c *catalog.Catalog, selected, installed map[string]bool) []*catalog.Item {
	var out []*catalog.Item
	for _, it := range c.Items {
		if !installed[it.ID] || selected[it.ID] {
			continue
		}
		if slices.ContainsFunc(it.Needs, func(n string) bool { return selected[n] }) {
			out = append(out, it)
		}
	}
	return out
}
