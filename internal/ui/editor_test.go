package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/engine"
)

// openFile starts the interface on an apps.json the way main does.
func openFile(t *testing.T, dir string) *driver {
	path := filepath.Join(dir, catalog.FileName)
	c, problems, err := catalog.ReadFile(path)
	m := New("9.9.9", c, engine.NewSimulated(2*time.Millisecond), dir, true, engine.LogFull)
	m.UseFile(path, problems, err)
	m.w, m.h = 110, 34
	d := &driver{t, m}
	d.check()
	return d
}

func (d *driver) key(k string) string {
	d.t.Helper()
	typ := map[string]tea.KeyType{"ctrl+s": tea.KeyCtrlS, "backspace": tea.KeyBackspace}[k]
	if typ == 0 {
		return d.press(k)
	}
	d.m.Update(tea.KeyMsg{Type: typ})
	return d.check()
}

func (d *driver) typ(s string) {
	for _, r := range s {
		d.press(string(r))
	}
}

func TestBrokenFileAsksToEditOrQuit(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, catalog.FileName), []byte("{\n \"items\": [,]\n}"), 0o644)
	d := openFile(t, dir)
	v := d.check()
	for _, s := range []string{ParseErrorMessage, "Edit", "Quit", "line 2"} {
		if !strings.Contains(strings.Join(strings.Fields(v), " "), s) {
			t.Fatalf("no %q:\n%s", s, v)
		}
	}
	if d.m.scan() != nil {
		t.Fatal("scanned a broken list")
	}
	// Quit is the second button.
	_, cmd := d.m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("q did not quit")
	}
	d = openFile(t, dir)
	v = d.press("enter") // Edit
	if !has("not readable")(v) || !has("items")(v) {
		t.Fatal(v)
	}
	v = d.press("enter") // restore the built-in list
	if d.m.screen != home || !d.m.ready() || !has("Install applications")(v) {
		t.Fatal(v)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, catalog.FileName+".broken")); !strings.Contains(string(b), "[,]") {
		t.Fatal("the broken file was not kept")
	}
}

func TestProblemIsFixedInTheEditor(t *testing.T) {
	dir := t.TempDir()
	doc := strings.Replace(string(catalog.Default()), `"group": "Command-line tools"`, `"group": "Nope"`, 1)
	os.WriteFile(filepath.Join(dir, catalog.FileName), []byte(doc), 0o644)
	d := openFile(t, dir)
	if !has("Nope")(d.check()) {
		t.Fatal(d.check())
	}
	v := d.press("enter")
	if !has("1 problem to fix")(v) {
		t.Fatal(v)
	}
	if v = d.press("esc"); !has("Fix 1 problem first")(v) || d.m.screen != editing {
		t.Fatal(v)
	}
	d.press("p", "enter")
	if d.m.ed.at != edItem {
		t.Fatal(d.check())
	}
	d.press("down", "down", "right") // another group
	d.key("ctrl+s")
	if v = d.check(); len(d.m.ed.problems) != 0 || !has("was saved")(v) {
		t.Fatal(v)
	}
	d.press("esc")
	if d.m.screen != home || !d.m.ready() || !d.m.scanning {
		t.Fatal(d.check())
	}
	if _, problems, err := catalog.ReadFile(filepath.Join(dir, catalog.FileName)); err != nil || len(problems) > 0 {
		t.Fatal(err, problems)
	}
}

func TestAddChangeAndRemoveAnApplication(t *testing.T) {
	dir := t.TempDir()
	d := openFile(t, dir)
	path := filepath.Join(dir, catalog.FileName)
	v := d.press("down", "down", "down", "down")
	if !has("▌ Edit the application list")(v) {
		t.Fatal(v)
	}
	d.press("enter", "a")
	d.typ("My Tool")
	for range 9 {
		d.press("down")
	}
	if f := d.m.ed.item.current(); f.key != "steps" {
		t.Fatal(f.key)
	}
	d.key("ctrl+s")
	if !has("missing the winget id")(d.check()) {
		t.Fatal(d.check())
	}
	d.press("enter", "enter", "down") // steps, first step, its id
	d.typ("Me.Tool")
	if v = d.key("ctrl+s"); !has("winget  Me.Tool")(v) {
		t.Fatal(v)
	}
	d.press("esc")
	v = d.key("ctrl+s")
	if !has("My Tool was saved")(v) || d.m.ed.at != edList {
		t.Fatal(v)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"id": "my-tool"`) || !strings.Contains(string(b), `"id": "Me.Tool"`) {
		t.Fatal("not in the file")
	}
	// Rename it; an application that needs it follows.
	it := d.m.ed.cat.Get("git")
	it.Needs = append(it.Needs, "my-tool")
	d.press("enter", "down")
	for range 7 {
		d.key("backspace")
	}
	d.typ("mytool")
	d.key("ctrl+s")
	if got := d.m.ed.cat.Get("git").Needs; got[len(got)-1] != "mytool" {
		t.Fatal(got)
	}
	// Remove it: Cancel first, then Remove.
	n := len(it.Needs)
	d.press("d", "enter")
	if d.m.ed.cat.Get("mytool") == nil {
		t.Fatal("removed on Cancel")
	}
	v = d.press("d")
	if !has("Git")(v) || !has("will no longer ask for it")(strings.Join(strings.Fields(ansi.Strip(v)), " ")) {
		t.Fatal(v)
	}
	d.press("r")
	if d.m.ed.cat.Get("mytool") != nil || len(d.m.ed.cat.Get("git").Needs) != n-1 {
		t.Fatal("not removed")
	}
	d.press("esc")
	if d.m.screen != home || d.m.cat.Get("mytool") != nil || d.m.cat.Get("git") == nil {
		t.Fatal(d.check())
	}
}

func TestScriptsAreEditedInATextArea(t *testing.T) {
	d := openFile(t, t.TempDir())
	d.press("down", "down", "down", "down", "enter", "a")
	d.typ("Hello")
	for range 9 {
		d.press("down")
	}
	d.press("enter", "enter", "right", "right", "right", "right") // winget → download → archive → github → ps
	if d.m.ed.step.choice("type") != "ps" {
		t.Fatal(d.m.ed.step.choice("type"))
	}
	d.press("down", "enter")
	d.typ("Write-Output hi")
	d.key("enter")
	d.typ("exit 0")
	d.press("esc")
	d.key("ctrl+s")
	d.press("esc")
	d.key("ctrl+s")
	if s := d.m.ed.cat.Get("hello").Steps[0]; s.Type != "ps" || s.Script != "Write-Output hi\nexit 0" {
		t.Fatalf("%#v", s)
	}
}

func TestScanShowsProgress(t *testing.T) {
	d := open(t, t.TempDir(), engine.NewSimulated(5*time.Millisecond), 100, 30)
	cmd := d.m.scan()
	done := make(chan tea.Msg)
	go func() { done <- cmd() }()
	seen := false
	for {
		select {
		case msg := <-done:
			d.m.Update(msg)
			if !seen {
				t.Fatal("never showed the progress")
			}
			if has("Looking at what is installed")(d.check()) {
				t.Fatal("still shown")
			}
			return
		case <-time.After(2 * time.Millisecond):
			d.m.Update(tickMsg(time.Now()))
			if v := d.check(); has("Looking at what is installed")(v) && has(" of 6")(v) {
				seen = true
			}
		}
	}
}

func TestNewerBuiltInListIsOffered(t *testing.T) {
	for _, update := range []bool{true, false} {
		dir := t.TempDir()
		path := filepath.Join(dir, catalog.FileName)
		c, _ := catalog.Load()
		c.Version = "2000-01-01"
		c.Groups = append(c.Groups, "Mine")
		c.Items = append(c.Items, &catalog.Item{ID: "mine", Name: "Mine", Group: "Mine", Target: "windows", Arch: catalog.Native, Steps: []catalog.Step{{Type: "winget", ID: "Me.Mine"}}})
		c.Get("boost").Steps[0].Script = "old"
		c.Index()
		if err := c.Save(path); err != nil {
			t.Fatal(err)
		}
		d := openFile(t, dir)
		if !has("Newer list of applications")(d.check()) || d.m.Init() == nil {
			t.Fatal(d.check())
		}
		if update {
			d.press("enter")
		} else {
			d.press("esc")
		}
		got, problems, err := catalog.ReadFile(path)
		builtIn, _ := catalog.Load()
		if err != nil || len(problems) > 0 || got.Version != builtIn.Version || got.Get("mine") == nil || !d.m.scanning {
			t.Fatal(update, err, problems, got.Version)
		}
		if fixed := got.Get("boost").Steps[0].Script != "old"; fixed != update {
			t.Fatal("update", update, "fixed", fixed)
		}
		d = openFile(t, dir) // asked once
		if has("Newer list of applications")(d.check()) {
			t.Fatal("asked again")
		}
	}
}
