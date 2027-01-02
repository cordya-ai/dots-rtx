package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/engine"
)

type driver struct {
	t *testing.T
	m *Model
}

func open(t *testing.T, dir string, b engine.Backend, w, h int) *driver {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	d := &driver{t, New("9.9.9", c, b, dir, true, engine.LoadLevel(dir))}
	d.m.w, d.m.h = w, h
	d.scan()
	return d
}

// lookForUpdates looks for newer versions the way the Update screen does.
func (d *driver) lookForUpdates() {
	d.m.checking = false
	newer, problems := d.m.backend.Updates(d.m.cat, d.m.inv, nil)
	d.m.Update(newerMsg{newer, problems})
	d.check()
}

func (d *driver) scan() {
	inv, problems := d.m.backend.Scan(d.m.cat, nil)
	d.m.Update(scanMsg{inv, problems})
	d.check()
}

// check makes sure every frame fills the window exactly and shows the name
// and version.
func (d *driver) check() string {
	d.t.Helper()
	v := ansi.Strip(d.m.View())
	lines := strings.Split(v, "\n")
	if len(lines) != d.m.h {
		d.t.Fatalf("screen %d: %d lines in a window of %d\n%s", d.m.screen, len(lines), d.m.h, v)
	}
	for _, l := range lines {
		if ansi.StringWidth(l) > d.m.w {
			d.t.Fatalf("screen %d: line of %d in a window of %d: %q", d.m.screen, ansi.StringWidth(l), d.m.w, l)
		}
	}
	if !strings.Contains(v, "Dots RTX") || !strings.Contains(v, "v9.9.9") ||
		!strings.Contains(v, "Copyright (C) 2027, Cordya AI.") {
		d.t.Fatalf("no banner:\n%s", v)
	}
	return v
}

func (d *driver) press(keys ...string) string {
	d.t.Helper()
	v := ""
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		for typ, name := range map[tea.KeyType]string{tea.KeyEnter: "enter", tea.KeyEsc: "esc", tea.KeyDown: "down", tea.KeyUp: "up", tea.KeyTab: "tab", tea.KeyPgDown: "pgdown", tea.KeyEnd: "end", tea.KeyHome: "home", tea.KeyLeft: "left", tea.KeyRight: "right"} {
			if name == k {
				msg = tea.KeyMsg{Type: typ}
			}
		}
		if k == " " {
			msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
		}
		d.m.Update(msg)
		v = d.check()
	}
	return v
}

func (d *driver) until(what string, f func(string) bool) string {
	d.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		d.m.Update(tickMsg(time.Now()))
		if d.m.scanning {
			d.m.scanning = false
			d.scan()
		}
		if v := d.check(); f(v) {
			return v
		}
	}
	d.t.Fatalf("never reached: %s\n%s", what, d.check())
	return ""
}

func has(s string) func(string) bool { return func(v string) bool { return strings.Contains(v, s) } }

func (d *driver) search(name string) {
	d.press("/")
	for _, r := range name {
		d.press(string(r))
	}
	d.press("enter")
}

func TestEveryScreenFits(t *testing.T) {
	for _, z := range [][2]int{{60, 18}, {80, 24}, {80, 30}, {120, 30}, {200, 60}} {
		d := open(t, t.TempDir(), engine.NewSimulated(time.Millisecond, "git", "wsl", "scoop", "vcpkg"), z[0], z[1])
		d.press("down", "enter")
		for range filters {
			d.press("end", "pgdown", "home", "right", "left", "f")
		}
		d.press("tab", "a", "enter", "pgdown", "esc", "esc")
		d.press("down", "enter")
		d.lookForUpdates()
		for range filters {
			d.press("end", "pgdown", "home", "right", "left", "f")
		}
		d.press("enter", "pgdown", "esc", "esc")
		d.press("up", "up", "enter", "d", "enter", "pgdown", "pgdown", "down")
	}
}

func TestInstallThenUninstall(t *testing.T) {
	d := open(t, t.TempDir(), engine.NewSimulated(time.Millisecond, "rustup", "vs-buildtools"), 110, 30)
	d.press("enter", "n")
	d.search("eza")
	d.press(" ")
	if v := d.press("enter"); !has("1 application will be installed")(v) {
		t.Fatal(v)
	}
	d.press("enter")
	d.until("result", has("Everything you picked is installed"))
	d.press("enter")

	d.press("down", "enter")
	v := d.check()
	if !has("Installed   3 found")(v) {
		t.Fatal(v)
	}
	d.search("rust")
	d.press(" ")
	if v = d.press("enter"); !has("depend on what you remove: eza")(v) {
		t.Fatal(v)
	}
	d.press("enter")
	d.until("result", has("Everything you picked was removed"))
	if d.m.has("rustup") || !d.m.has("eza") {
		t.Fatal(d.m.inv)
	}
}

func TestUpdate(t *testing.T) {
	dir := t.TempDir()
	d := open(t, dir, engine.NewSimulated(3*time.Millisecond, "git", "powershell", "procs", "steam", "llama-cpp"), 110, 30)
	d.press("down", "down")
	if v := d.press("enter"); !has("Looking for newer versions")(v) {
		t.Fatal(v)
	}
	d.lookForUpdates()
	v := d.check() // llama.cpp has no way to update
	if !has("Update   4 found, 4 selected")(v) || !has("1.0 → 1.1")(v) || has("llama.cpp")(v) {
		t.Fatal(v)
	}
	if v = d.press("enter"); !has("4 applications will be updated")(v) || has("needed by your selection")(v) {
		t.Fatal(v)
	}
	d.press("enter")
	d.until("second", has("1 of 4"))
	d.press("c", "y")
	d.until("canceled", has("Finished in"))

	d = open(t, dir, d.m.backend, 110, 30) // the run survives a restart of the app
	if v = d.check(); !has("Resume the last update")(v) {
		t.Fatal(v)
	}
	d.press("enter")
	d.until("result", has("Everything you picked is up to date"))
	d.press("enter")
	if d.m.inv["git"] != "1.1" || d.m.inv["steam"] != "1.1" || d.m.inv["llama-cpp"] != "1.0" {
		t.Fatal(d.m.inv)
	}
	d.press("down", "down", "enter")
	d.lookForUpdates()
	if v = d.press("enter"); !has("nothing to update")(v) || !has("No newer versions found")(v) {
		t.Fatal(v)
	}
}

func TestPauseCancelResume(t *testing.T) {
	dir := t.TempDir()
	b := engine.NewSimulated(3*time.Millisecond, "rustup", "vs-buildtools")
	d := open(t, dir, b, 100, 30)
	d.press("enter", "n")
	for _, n := range []string{"eza", "git-delta", "procs"} {
		d.press("/", "esc")
		d.search(n)
		d.press(" ")
	}
	d.press("enter", "enter")
	d.until("download", has("Downloading"))
	d.press("p")
	d.until("paused", has("Paused   "))
	d.press("p")
	d.until("second", has("1 of 3"))
	d.press("c")
	if v := d.check(); !has("Cancel the rest?")(v) {
		t.Fatal(v)
	}
	d.press("n", "c", "y")
	v := d.until("result", has("Finished in"))
	if !has("not run")(v) {
		t.Fatal(v)
	}

	d = open(t, dir, b, 100, 30)
	if v := d.check(); !has("Resume the last install")(v) {
		t.Fatal(v)
	}
	d.press("enter")
	d.until("result", has("Everything you picked is installed"))
	d.press("enter")
	if v := d.check(); has("Resume")(v) {
		t.Fatal(v)
	}
}

func TestLogLevel(t *testing.T) {
	dir := t.TempDir()
	d := open(t, dir, engine.NewSimulated(3*time.Millisecond), 100, 30)
	if v := d.press("down", "down", "down", "enter"); !has("Log level: warning")(v) {
		t.Fatal(v)
	}
	d = open(t, dir, d.m.backend, 100, 30) // remembered
	if v := d.check(); !has("Log level: warning")(v) {
		t.Fatal(v)
	}
	d.press("enter", "n")
	d.search("eza")
	d.press(" ", "enter", "enter")
	if v := d.until("quiet log", has("Nothing to report at log level warning")); has("Simulated")(v) {
		t.Fatal(v)
	}
	d.press("v")
	d.press("v")
	d.until("full log", has("Simulated"))
	d.until("result", has("Finished in"))
	if engine.LoadLevel(dir) != engine.LogFull {
		t.Fatal("not saved")
	}
}
