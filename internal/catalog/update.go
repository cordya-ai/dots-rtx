package catalog

import (
	"regexp"
	"strings"
)

// VenvPython is the Python of the AI environment that the built-in list uses.
const VenvPython = `C:\venvs\ai\Scripts\python.exe`

// UpdateSteps returns what brings an installed application to its newest
// version, or nothing when Dots RTX has no way to do that. The engine runs a
// winget step as an upgrade.
func (i *Item) UpdateSteps() []Step {
	if i.Detect == nil || len(i.Detect.Values) == 0 || len(i.Steps) == 0 {
		return nil
	}
	values := strings.Join(i.Detect.Values, " ")
	switch first := i.Steps[0].Type; i.Detect.Type {
	case "npm", "cargo", "gem":
		if first == "ps" {
			return i.Steps // these tools fetch the newest version each time
		}
	case "apt":
		if first == "wsl" {
			return i.Steps
		}
	case "uv":
		if first == "ps" {
			return []Step{{Type: "ps", Script: "uv tool upgrade " + values}}
		}
	case "pip":
		if first != "ps" {
			return nil
		}
		if i.Pinned() != "" {
			return i.Steps
		}
		// A conflict with another package goes to the log; pip check says which.
		return []Step{{Type: "ps", Script: "$py = '" + VenvPython + "'\n& $py -m pip install --upgrade " + values +
			"\nif ($LASTEXITCODE) { exit $LASTEXITCODE }\n& $py -m pip check\nexit 0"}}
	default:
		for _, s := range i.Steps {
			if s.Type != first {
				return nil
			}
		}
		if first == "winget" || (first == "github" && i.Detect.Type == "registry") {
			return i.Steps
		}
	}
	return nil
}

// Pinned is the exact version of a Python package that the list asks for, or
// empty when it takes the newest. Such a package moves only with the list.
func (i *Item) Pinned() string {
	if i.Detect == nil || i.Detect.Type != "pip" || len(i.Detect.Values) == 0 {
		return ""
	}
	re := regexp.MustCompile(`(?i)(?:^|["'\s])` + regexp.QuoteMeta(i.Detect.Values[0]) + `==([^"'\s]+)`)
	for _, s := range i.Steps {
		if m := re.FindStringSubmatch(s.Script); m != nil {
			return m[1]
		}
	}
	return ""
}
