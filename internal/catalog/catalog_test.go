package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltInListIsSound(t *testing.T) {
	c, problems, err := ParseLoose(Default())
	if err != nil || len(problems) > 0 {
		t.Fatal(err, problems)
	}
	for _, g := range []string{"Steam games"} {
		for _, x := range c.Groups {
			if x == g {
				t.Fatalf("group %q is still there", g)
			}
		}
	}
	for _, id := range []string{"goodsync", "microsoft-whiteboard", "steam-730"} {
		if c.Get(id) != nil {
			t.Fatalf("%s is still in the list", id)
		}
	}
}

func TestSyntaxErrorSaysWhere(t *testing.T) {
	_, _, err := ParseLoose([]byte("{\n \"version\": \"x\",\n \"items\": [ ,\n]}"))
	var se *SyntaxError
	if !errors.As(err, &se) || se.Line != 3 || se.Col != 13 {
		t.Fatalf("%#v", err)
	}
	_, _, err = ParseLoose([]byte(`{"items": [{"id": 5}]}`))
	if !errors.As(err, &se) || !strings.Contains(se.Msg, "should be string") {
		t.Fatalf("%v", err)
	}
}

func TestProblemsAreFound(t *testing.T) {
	doc := `{"version": "1", "groups": ["Tools"], "items": [
	 {"id": "a", "name": "A", "group": "Tools", "target": "windows", "arch": "native", "steps": [{"type": "winget", "id": "X.A"}], "colour": "red"},
	 {"id": "b", "name": "B", "group": "Games", "target": "windows", "arch": "native", "steps": [{"type": "winget", "id": "X.B"}]},
	 {"id": "c", "name": "C", "group": "Tools", "target": "windows", "arch": "native", "needs": ["zzz"], "steps": [{"type": "winget", "id": "X.C"}]},
	 {"id": "d", "name": "D", "group": "Tools", "target": "mac", "arch": "native", "steps": [{"type": "winget", "id": "X.D"}]},
	 {"id": "e", "name": "E", "group": "Tools", "target": "windows", "arch": "native", "steps": [{"type": "ps"}]},
	 {"id": "e", "name": "E2", "group": "Tools", "target": "windows", "arch": "native", "steps": [{"type": "teleport"}]}
	]}`
	c, problems, err := ParseLoose([]byte(doc))
	if err != nil || c == nil {
		t.Fatal(err)
	}
	want := []string{`a: unknown setting "colour"`, `b: group "Games" is not in the list of groups`, `c: refers to unknown application "zzz"`,
		`d: target must be windows or wsl`, `e: the "ps" step is missing the script`, `e: another application has the same id`, `unknown step type "teleport"`}
	var got []string
	for _, p := range problems {
		got = append(got, p.String())
	}
	all := strings.Join(got, "\n")
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("missing %q in\n%s", w, all)
		}
	}
	if _, err := Parse([]byte(doc)); err == nil {
		t.Fatal("Parse accepted it")
	}
}

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", FileName)
	c, problems, err := ReadFile(path)
	if err != nil || len(problems) > 0 || len(c.Items) == 0 {
		t.Fatal(err, problems)
	}
	if b, _ := os.ReadFile(path); string(b) != string(Default()) {
		t.Fatal("the built-in list was not written")
	}
	c.Items = c.Items[:3]
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("no backup", err)
	}
	c2, _, _ := ReadFile(path)
	if len(c2.Items) != 3 {
		t.Fatal(len(c2.Items))
	}
	os.WriteFile(path, []byte("{oops"), 0o644)
	if _, _, err := ReadFile(path); err == nil {
		t.Fatal("broken file read")
	}
	if err := Restore(path, ".broken"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path + ".broken"); string(b) != "{oops" {
		t.Fatal("broken file not kept")
	}
	if _, problems, err := ReadFile(path); err != nil || len(problems) > 0 {
		t.Fatal(err, problems)
	}
}

// Saving and reading back gives the same list.
func TestRoundTrip(t *testing.T) {
	c, _ := Load()
	b, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(Default()) {
		t.Fatal("the built-in list is not stored the way Save writes it")
	}
}

func TestMergeKeepsWhatTheUserAdded(t *testing.T) {
	builtIn, _ := Load()
	old, _ := Load()
	old.Version = "2000-01-01"
	old.Groups = append(old.Groups, "Mine")
	old.Items = append(old.Items[1:], &Item{ID: "mine", Name: "Mine", Group: "Mine", Target: "windows", Arch: Native, Steps: []Step{{Type: "winget", ID: "Me.Mine"}}})
	old.Items[0].Name = "changed"
	old.Index()
	if !Newer(old, builtIn) || Newer(builtIn, builtIn) {
		t.Fatal("Newer")
	}
	m := Merge(old, builtIn)
	if m.Version != builtIn.Version || m.Get("mine") == nil || m.Get(builtIn.Items[0].ID) == nil || m.Get(old.Items[0].ID).Name == "changed" {
		t.Fatal("merge")
	}
	if p := m.Problems(); len(p) > 0 {
		t.Fatal(p)
	}
}
