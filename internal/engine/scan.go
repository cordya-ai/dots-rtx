package engine

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

const venvPython = catalog.VenvPython

// listers ask one tool for everything it manages, as lower-case name to
// version. A tool that is not there manages nothing.
var listers = map[string]func() (map[string]string, error){
	"winget": listWinget,
	"pip": func() (map[string]string, error) {
		if _, err := os.Stat(venvPython); err != nil {
			return nil, nil
		}
		m, err := listTool(pipLine, venvPython, "-m", "pip", "list", "--format", "freeze", "--disable-pip-version-check")
		out := map[string]string{}
		for n, v := range m {
			out[pipName(n)] = v
		}
		return out, err
	},
	"uv":    func() (map[string]string, error) { return listTool(nameVersion, "uv", "tool", "list") },
	"cargo": func() (map[string]string, error) { return listTool(nameVersion, "cargo", "install", "--list") },
	"gem":   func() (map[string]string, error) { return listTool(gemLine, "gem", "list", "--local") },
	"vscode": func() (map[string]string, error) {
		return listTool(atLine, "code", "--list-extensions", "--show-versions")
	},
	"docker": func() (map[string]string, error) {
		return listTool(wholeLine, "docker", "image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	},
	"npm":    listNpm,
	"driver": listDriver,
}

var (
	nameVersion = regexp.MustCompile(`^([a-zA-Z0-9][\w.-]*) v([\w.+-]+)`)
	gemLine     = regexp.MustCompile(`^(\S+) \((?:default: )?([\w.]+)`)
	atLine      = regexp.MustCompile(`^(\S+)@(\S+)$`)
	pipLine     = regexp.MustCompile(`^([\w.-]+)(?:==| @ )(\S+)`)
	wholeLine   = regexp.MustCompile(`^(\S+)()$`)
)

// pipName makes the spellings of a Python package the same: pip prints
// huggingface_hub for huggingface-hub.
func pipName(n string) string { return strings.ReplaceAll(strings.ToLower(n), "_", "-") }

func listTool(re *regexp.Regexp, name string, args ...string) (map[string]string, error) {
	if _, err := exec.LookPath(name); err != nil {
		return nil, nil
	}
	out, code, err := output(name, args...)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("%s stopped with code %d", filepath.Base(name), code)
	}
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if f := re.FindStringSubmatch(l); f != nil {
			m[strings.ToLower(f[1])] = f[2]
		}
	}
	return m, nil
}

// listWinget uses the export file, because the table that "winget list"
// prints is translated and cut to the window.
func listWinget() (map[string]string, error) {
	if _, err := exec.LookPath("winget"); err != nil {
		return nil, fmt.Errorf("winget is missing. Install App Installer from the Microsoft Store")
	}
	d, err := os.MkdirTemp("", "dots-rtx")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(d)
	f := filepath.Join(d, "installed.json")
	_, code, err := output("winget", "export", "--output", f, "--include-versions", "--accept-source-agreements", "--disable-interactivity")
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, fmt.Errorf("winget export stopped with code 0x%08X", uint32(code))
	}
	return parseExport(b)
}

func parseExport(b []byte) (map[string]string, error) {
	var x struct {
		Sources []struct {
			Packages []struct{ PackageIdentifier, Version string }
		}
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &x); err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, s := range x.Sources {
		for _, p := range s.Packages {
			m[strings.ToLower(p.PackageIdentifier)] = p.Version
		}
	}
	return m, nil
}

func listNpm() (map[string]string, error) {
	if _, err := exec.LookPath("npm"); err != nil {
		return nil, nil
	}
	out, _, err := output("npm", "ls", "--global", "--depth", "0", "--json") // nonzero on harmless problems
	if err != nil {
		return nil, err
	}
	var x struct {
		Dependencies map[string]struct{ Version string }
	}
	i := strings.Index(out, "{")
	if i < 0 {
		return nil, fmt.Errorf("npm gave no list")
	}
	if err := json.NewDecoder(strings.NewReader(out[i:])).Decode(&x); err != nil {
		return nil, err
	}
	m := map[string]string{}
	for n, d := range x.Dependencies {
		m[strings.ToLower(n)] = d.Version
	}
	return m, nil
}

func listDriver() (map[string]string, error) {
	out, code, err := output("nvidia-smi", "--query-gpu=driver_version", "--format=csv,noheader")
	if err != nil || code != 0 || out == "" {
		return nil, nil
	}
	v, _, _ := strings.Cut(out, "\n")
	return map[string]string{"nvidia-smi": v}, nil
}

// all reports whether every value is in m, and the version of the first.
func all(m map[string]string, values []string) (string, bool) {
	for _, v := range values {
		if _, ok := m[strings.ToLower(v)]; !ok {
			return "", false
		}
	}
	return m[strings.ToLower(values[0])], true
}

// Scan looks at the computer once per tool, all tools at the same time.
func (r *Real) Scan(c *catalog.Catalog, progress Progress) (map[string]string, []string) {
	refreshPath()
	groups := map[string][]*catalog.Item{}
	for _, it := range c.Items {
		if it.Detect == nil {
			continue
		}
		t := it.Detect.Type
		switch t {
		case "apt", "wsl", "distro":
			t = "ubuntu"
		case "path", "command", "registry", "steam":
			t = "windows"
		}
		groups[t] = append(groups[t], it)
	}
	return each(groups, progress, func(t string, items []*catalog.Item, add func(id, version string)) error {
		switch t {
		case "ubuntu":
			return r.scanUbuntu(items, add)
		case "windows":
			scanWindows(items, add)
			return nil
		}
		list := listers[t]
		if list == nil {
			return fmt.Errorf("no way to look for it")
		}
		m, err := list()
		if err != nil {
			return err
		}
		for _, it := range items {
			if v, ok := all(m, it.Detect.Values); ok {
				add(it.ID, v)
			}
		}
		return nil
	})
}

// each looks at every group at the same time and collects what look adds.
func each(groups map[string][]*catalog.Item, progress Progress, look func(t string, items []*catalog.Item, add func(id, version string)) error) (map[string]string, []string) {
	var (
		mu       sync.Mutex
		wait     sync.WaitGroup
		found    = map[string]string{}
		problems []string
	)
	add := func(id, version string) { mu.Lock(); found[id] = version; mu.Unlock() }
	left := map[string]bool{}
	for t := range groups {
		left[t] = true
	}
	report := func() {
		if progress == nil {
			return
		}
		var names []string
		for t := range left {
			names = append(names, scanLabel(t))
		}
		sort.Strings(names)
		progress(len(groups)-len(left), len(groups), names)
	}
	report()
	for t, items := range groups {
		wait.Add(1)
		go func() {
			defer wait.Done()
			err := look(t, items, add)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				problems = append(problems, t+": "+err.Error())
			}
			delete(left, t)
			report()
		}()
	}
	wait.Wait()
	sort.Strings(problems)
	return found, problems
}

func pathFound(patterns []string) bool {
	for _, p := range patterns {
		if m, _ := filepath.Glob(expand(p)); len(m) > 0 {
			return true
		}
	}
	return false
}

func scanWindows(items []*catalog.Item, add func(id, version string)) {
	entries := uninstallList()
	for _, it := range items {
		for _, v := range it.Detect.Values {
			switch it.Detect.Type {
			case "path":
				if pathFound([]string{v}) {
					add(it.ID, "")
				}
			case "command":
				// WindowsApps holds store placeholders and unrelated aliases.
				if p, err := exec.LookPath(v); err == nil && !strings.Contains(p, "WindowsApps") {
					add(it.ID, "")
				}
			case "registry", "steam":
				var re *regexp.Regexp
				if it.Detect.Type == "registry" {
					re = regexp.MustCompile(v)
				}
				for _, e := range entries {
					if (re != nil && re.MatchString(e.name)) || (re == nil && e.key == "Steam App "+v) {
						add(it.ID, e.version)
						break
					}
				}
			}
		}
	}
}

// scanUbuntu asks everything in one go, because starting Ubuntu is slow.
func (r *Real) scanUbuntu(items []*catalog.Item, add func(id, version string)) error {
	if _, err := exec.LookPath("wsl.exe"); err != nil {
		return nil
	}
	distro := findDistro()
	if distro == "" {
		return nil
	}
	var sb strings.Builder
	for _, it := range items {
		switch it.Detect.Type {
		case "distro":
			add(it.ID, "")
		case "wsl":
			fmt.Fprintf(&sb, "v=$( { %s ; } 2>/dev/null | head -n 1) ; [ -n \"$v\" ] && echo \"=%s=$v\"\n", it.Detect.Values[0], it.ID)
		case "apt":
			fmt.Fprintf(&sb, "v=$(dpkg-query -W -f '${db:Status-Status} ${Version}\\n' %s 2>/dev/null); [ \"$(grep -c '^installed ' <<< \"$v\")\" = %d ] && echo \"=%s=$(head -n 1 <<< \"${v#installed }\")\"\n",
				strings.Join(it.Detect.Values, " "), len(it.Detect.Values), it.ID)
		}
	}
	args := []string{"-d", distro}
	if u, code, err := output("wsl.exe", "-d", distro, "-u", "root", "--exec", "id", "-un", "1000"); err == nil && code == 0 && u != "" {
		args = append(args, "-u", u)
	} else {
		args = append(args, "-u", "root")
	}
	args = append(args, "--exec", "bash", "-c", "echo "+base64.StdEncoding.EncodeToString([]byte(sb.String()+"echo =end=\n"))+" | base64 -d | bash -l")
	out, _, err := output("wsl.exe", args...)
	if err != nil {
		return err
	}
	if !strings.Contains(out, "=end=") {
		return fmt.Errorf("%s did not answer. Restart Windows if you just installed it", distro)
	}
	for _, l := range strings.Split(out, "\n") {
		if t, ok := strings.CutPrefix(l, "="); ok {
			if id, v, ok := strings.Cut(t, "="); ok && id != "end" {
				if v == "yes" || strings.HasPrefix(v, "/") || id == "wsl-user" {
					v = ""
				}
				add(id, strings.TrimPrefix(v, "uv "))
			}
		}
	}
	return nil
}
