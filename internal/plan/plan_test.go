package plan

import (
	"slices"
	"testing"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

func TestWholeCatalogOrder(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]bool{}
	for _, it := range c.Items {
		all[it.ID] = true
	}
	p, err := Build(c, all, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Entries)+len(p.Manual) != len(c.Items) {
		t.Fatalf("lost items: %d+%d of %d", len(p.Entries), len(p.Manual), len(c.Items))
	}
	rank := map[catalog.Arch]int{catalog.Native: 0, catalog.Emulated: 1, catalog.Unverified: 2}
	pos := map[string]int{}
	last := 0
	for i, e := range p.Entries {
		if r := rank[e.Item.Arch]; r < last {
			t.Fatalf("%s (%s) runs after a later phase began", e.Item.Name, e.Item.Arch)
		} else {
			last = r
		}
		pos[e.Item.ID] = i
	}
	for _, e := range p.Entries {
		for _, n := range append(append([]string{}, e.Item.Needs...), e.Item.After...) {
			if j, ok := pos[n]; ok && j > pos[e.Item.ID] {
				t.Errorf("%s runs before %s", e.Item.ID, n)
			}
		}
	}
}

// Any single pick must also work: its prerequisites come along and are marked.
func TestEverySinglePick(t *testing.T) {
	c, _ := catalog.Load()
	for _, it := range c.Items {
		p, err := Build(c, map[string]bool{it.ID: true}, nil)
		if err != nil {
			t.Errorf("%s: %v", it.ID, err)
			continue
		}
		for _, e := range p.Entries {
			if e.Added == (e.Item.ID == it.ID) {
				t.Errorf("%s: wrong Added flag on %s", it.ID, e.Item.ID)
			}
		}
	}
}

func ids(p *Plan) (out []string) {
	for _, e := range p.Entries {
		out = append(out, e.Item.ID)
	}
	return
}

func TestInstalledPrerequisitesAreSkipped(t *testing.T) {
	c, _ := catalog.Load()
	p, err := Build(c, map[string]bool{"eza": true}, map[string]bool{"rustup": true})
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(p); !slices.Equal(got, []string{"vs-buildtools", "eza"}) {
		t.Fatal(got)
	}
}

func TestRemoval(t *testing.T) {
	c, _ := catalog.Load()
	sel := map[string]bool{"rustup": true, "eza": true, "nvidia-driver": true}
	p := BuildRemoval(c, sel)
	if got := ids(p); !p.Remove || !slices.Equal(got, []string{"eza", "rustup"}) {
		t.Fatal(got)
	}
	d := Dependents(c, sel, map[string]bool{"procs": true, "eza": true, "git": true})
	if len(d) != 1 || d[0].ID != "procs" {
		t.Fatalf("%+v", d)
	}
}
