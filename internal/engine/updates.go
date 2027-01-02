package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

// outdated ask one tool what has a newer version, as lower-case name to that
// version.
var outdated = map[string]func() (map[string]string, error){
	"npm": outdatedNpm,
	"uv":  func() (map[string]string, error) { return listTool(uvNewer, "uv", "tool", "list", "--outdated") },
	"gem": func() (map[string]string, error) { return listTool(gemNewer, "gem", "outdated") },
}

var (
	uvNewer    = regexp.MustCompile(`^([a-zA-Z0-9][\w.-]*) v\S+ .*\[latest: v?([^\]\s]+)\]`)
	gemNewer   = regexp.MustCompile(`^(\S+) \(\S+ < ([^)\s]+)\)`)
	cargoFound = regexp.MustCompile(`^(\S+) = "([^"]+)"`)
	aptNewer   = regexp.MustCompile(`^([^/\s]+)/\S+ (\S+) `)
)

// Updates asks each tool once, all tools at the same time.
func (r *Real) Updates(c *catalog.Catalog, installed map[string]string, progress Progress) (map[string]string, []string) {
	refreshPath()
	groups := map[string][]*catalog.Item{}
	for _, it := range c.Items {
		if _, ok := installed[it.ID]; !ok || len(it.UpdateSteps()) == 0 {
			continue
		}
		t := it.Detect.Type
		switch {
		case it.Steps[0].Type == "winget", it.Steps[0].Type == "github":
			t = it.Steps[0].Type
		case t == "apt":
			t = "ubuntu"
		}
		groups[t] = append(groups[t], it)
	}
	return each(groups, progress, func(t string, items []*catalog.Item, add func(id, version string)) error {
		switch t {
		case "winget":
			return wingetUpdates(items, add)
		case "github":
			return githubUpdates(items, installed, add)
		case "ubuntu":
			return aptUpdates(items, add)
		case "pip":
			return pipUpdates(items, installed, add)
		case "cargo":
			return cargoUpdates(items, installed, add)
		}
		m, err := outdated[t]()
		if err == nil {
			addOutdated(items, m, add)
		}
		return err
	})
}

// addOutdated adds the items of which at least one part has a newer version.
func addOutdated(items []*catalog.Item, m map[string]string, add func(id, version string)) {
	for _, it := range items {
		for _, v := range it.Detect.Values {
			if newer, ok := m[strings.ToLower(v)]; ok {
				if len(it.Detect.Values) > 1 {
					newer = v + " " + newer
				}
				add(it.ID, newer)
				break
			}
		}
	}
}

// --- winget

// wingetUpdates reads the table of "winget upgrade", which has no form meant
// for programs. Its words are translated, so it only looks for known ids.
func wingetUpdates(items []*catalog.Item, add func(id, version string)) error {
	ids := map[string][]string{}
	for _, it := range items {
		k := strings.ToLower(it.Steps[0].ID)
		ids[k] = append(ids[k], it.ID)
	}
	lines, code, err := consoleLines("winget", "upgrade", "--accept-source-agreements", "--disable-interactivity")
	if err != nil {
		return err
	}
	found := false
	for _, l := range lines {
		id, newer := upgradeRow(l, func(s string) bool { return ids[s] != nil })
		for _, x := range ids[id] {
			add(x, newer)
			found = true
		}
	}
	switch uint32(code) {
	case 0, 0x8A150014, 0x8A15002B: // the last two: nothing to update
		return nil
	}
	if found {
		return nil // one of the sources did not answer
	}
	return fmt.Errorf("winget upgrade stopped with code 0x%08X", uint32(code))
}

// upgradeRow takes "Name Id Version Available Source" apart. Names and old
// versions may hold spaces, and the source is missing when there is only one.
func upgradeRow(line string, known func(string) bool) (id, newer string) {
	f := strings.Fields(line)
	for i := len(f) - 1; i > 0; i-- {
		if id = strings.ToLower(f[i]); !known(id) {
			continue
		}
		rest := f[i+1:]
		if n := len(rest); n > 0 && (rest[n-1] == "winget" || rest[n-1] == "msstore") {
			rest = rest[:n-1]
		}
		if len(rest) < 2 {
			return "", ""
		}
		return id, rest[len(rest)-1]
	}
	return "", ""
}

// consoleLines runs a program that fits its output to the console, in a very
// wide one.
func consoleLines(name string, args ...string) ([]string, int, error) {
	const cols = 500
	if _, err := exec.LookPath(name); err != nil {
		return nil, -1, fmt.Errorf("%s is missing", name)
	}
	p, err := startProcess(command{name: name, args: args, pty: true, cols: cols})
	if err != nil {
		return nil, -1, err
	}
	var lines []string
	scr := newScreen(cols, 50, func(t string) { lines = append(lines, t) })
	read := make(chan struct{})
	go func() {
		defer close(read)
		b := make([]byte, 32<<10)
		for {
			n, err := p.Read(b)
			scr.Write(b[:n])
			if err != nil {
				return
			}
		}
	}()
	late := time.AfterFunc(3*time.Minute, p.Kill)
	code, err := p.Wait()
	if !late.Stop() && err == nil {
		err = errors.New("it took too long")
	}
	select {
	case <-read:
	case <-time.After(5 * time.Second):
		return nil, code, errors.New("its output did not end")
	}
	for y := range scr.rows { // what is still on the screen
		lines = append(lines, scr.row(y))
	}
	return lines, code, err
}

// --- other tools

func outdatedNpm() (map[string]string, error) {
	if _, err := exec.LookPath("npm"); err != nil {
		return nil, nil
	}
	out, _, err := output("npm", "outdated", "--global", "--json") // code 1 means there are some
	if err != nil {
		return nil, err
	}
	i := strings.Index(out, "{")
	if i < 0 {
		return nil, nil
	}
	var x map[string]json.RawMessage
	if err := json.NewDecoder(strings.NewReader(out[i:])).Decode(&x); err != nil {
		return nil, err
	}
	if e := x["error"]; e != nil {
		var why struct{ Summary string }
		json.Unmarshal(e, &why)
		if why.Summary != "" {
			return nil, errors.New(why.Summary)
		}
	}
	m := map[string]string{}
	for n, raw := range x {
		var d struct{ Current, Latest string }
		if json.Unmarshal(raw, &d) == nil && newerVersion(d.Latest, d.Current) {
			m[strings.ToLower(n)] = d.Latest
		}
	}
	return m, nil
}

// pipUpdates leaves a package with a version fixed in the list to the list:
// it moves when the list does.
func pipUpdates(items []*catalog.Item, installed map[string]string, add func(id, version string)) error {
	var free []*catalog.Item
	for _, it := range items {
		if pin := it.Pinned(); pin == "" {
			free = append(free, it)
		} else if newerVersion(pin, installed[it.ID]) {
			add(it.ID, pin)
		}
	}
	if len(free) == 0 {
		return nil
	}
	out, code, err := output(venvPython, "-m", "pip", "list", "--outdated", "--format", "json", "--disable-pip-version-check")
	if err != nil {
		return err
	}
	i := strings.Index(out, "[{")
	if i < 0 {
		if code != 0 {
			return fmt.Errorf("pip stopped with code %d", code)
		}
		return nil
	}
	var x []struct {
		Name   string
		Latest string `json:"latest_version"`
	}
	if err := json.NewDecoder(strings.NewReader(out[i:])).Decode(&x); err != nil {
		return err
	}
	m := map[string]string{}
	for _, p := range x {
		m[pipName(p.Name)] = p.Latest
	}
	addOutdated(free, m, add)
	return nil
}

func cargoUpdates(items []*catalog.Item, installed map[string]string, add func(id, version string)) error {
	for _, it := range items {
		name := it.Detect.Values[0]
		out, code, err := output("cargo", "search", "--limit", "1", "--color", "never", name)
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("cargo search stopped with code %d", code)
		}
		for _, l := range strings.Split(out, "\n") {
			if f := cargoFound.FindStringSubmatch(l); f != nil && f[1] == name && newerVersion(f[2], installed[it.ID]) {
				add(it.ID, f[2])
			}
		}
	}
	return nil
}

func githubUpdates(items []*catalog.Item, installed map[string]string, add func(id, version string)) error {
	for _, it := range items {
		rel, status, err := latestRelease(it.Steps[0].Repo)
		if err != nil {
			return err
		}
		if status != "" {
			return fmt.Errorf("GitHub answered %s", status)
		}
		if v := strings.TrimPrefix(rel.Tag, "v"); newerVersion(v, installed[it.ID]) {
			add(it.ID, v)
		}
	}
	return nil
}

// aptUpdates refreshes Ubuntu's package lists first. That changes no package.
func aptUpdates(items []*catalog.Item, add func(id, version string)) error {
	distro := findDistro()
	if distro == "" {
		return nil
	}
	out, code, err := output("wsl.exe", "-d", distro, "-u", "root", "--exec", "bash", "-c",
		"export LC_ALL=C; apt-get -qq update >/dev/null 2>&1 || echo =stale=; apt list --upgradable 2>/dev/null; echo =end=")
	if err != nil {
		return err
	}
	if !strings.Contains(out, "=end=") {
		return fmt.Errorf("%s did not answer (code %d)", distro, code)
	}
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if f := aptNewer.FindStringSubmatch(l); f != nil {
			m[strings.ToLower(f[1])] = f[2]
		}
	}
	addOutdated(items, m, add)
	if strings.Contains(out, "=stale=") {
		return errors.New("its package lists could not be refreshed, so newer versions may be missing")
	}
	return nil
}

// newerVersion compares the numbers in two versions. It says no when either
// has none, so an application never comes back as outdated by mistake.
func newerVersion(a, b string) bool {
	x, y := numbers(a), numbers(b)
	return len(x) > 0 && len(y) > 0 && slices.Compare(x, y) > 0
}

var digits = regexp.MustCompile(`^v?(\d+(?:\.\d+)*)`)

func numbers(v string) []int {
	m := digits.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return nil
	}
	var out []int
	for _, p := range strings.Split(m[1], ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	for len(out) > 1 && out[len(out)-1] == 0 { // 1.2 and 1.2.0 are the same
		out = out[:len(out)-1]
	}
	return out
}
