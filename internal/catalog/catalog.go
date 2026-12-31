// Package catalog holds the embedded list of applications the installer knows.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
)

//go:embed catalog.json
var raw []byte

// Arch says how an application runs on the ProArt P16.
type Arch string

const (
	Native     Arch = "native"     // ARM64 build, Windows or Linux
	Emulated   Arch = "emulated"   // x86/x64 build under Prism
	Unverified Arch = "unverified" // nobody has confirmed how it runs
)

func (a Arch) Label() string {
	switch a {
	case Native:
		return "Native ARM64"
	case Emulated:
		return "Emulated"
	}
	return "Not verified"
}

// Step is one action. Which fields matter depends on Type.
type Step struct {
	Type string `json:"type"` // see check for the list

	ID       string `json:"id,omitempty"`       // winget
	Arch     string `json:"arch,omitempty"`     // winget
	Source   string `json:"source,omitempty"`   // winget, default "winget"
	Override string `json:"override,omitempty"` // winget

	URL   string   `json:"url,omitempty"`   // download, archive, page, github fallback
	MD5   string   `json:"md5,omitempty"`   // download
	Args  []string `json:"args,omitempty"`  // download, github
	Dest  string   `json:"dest,omitempty"`  // archive
	Repo  string   `json:"repo,omitempty"`  // github
	Match string   `json:"match,omitempty"` // github

	Script  string `json:"script,omitempty"`  // ps, wsl
	Lenient bool   `json:"lenient,omitempty"` // ps: vendor script, do not stop on soft errors
	Root    bool   `json:"root,omitempty"`    // wsl

	Image string `json:"image,omitempty"` // docker
	Hint  string `json:"hint,omitempty"`  // page
	Name  string `json:"name,omitempty"`  // builtin

	Paths []string `json:"paths,omitempty"` // delete; %NAME% is expanded
}

// Detect says how to tell whether an application is installed.
type Detect struct {
	Type   string   `json:"type"` // see engine.Real.Scan
	Values []string `json:"values"`
}

// Item is one application the user can pick.
type Item struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Group   string   `json:"group"`
	Target  string   `json:"target"` // windows or wsl
	Arch    Arch     `json:"arch"`
	Default bool     `json:"default"`
	Vendor  string   `json:"vendor,omitempty"`
	Note    string   `json:"note,omitempty"`
	Needs   []string `json:"needs,omitempty"` // installed first, and required
	After   []string `json:"after,omitempty"` // installed first if also selected
	Admin   string   `json:"admin,omitempty"` // required, forbidden or empty
	Covers  []string `json:"covers,omitempty"`
	Sources []string `json:"sources"`
	Steps   []Step   `json:"steps"`

	Detect *Detect `json:"detect,omitempty"`
	Remove []Step  `json:"remove,omitempty"`
	Keep   string  `json:"keep,omitempty"` // why this app does not remove it
}

// Manual reports whether the user has to finish this one by hand.
func (i *Item) Manual() bool { return i.Steps[0].Type == "page" }

// Page is the address to open when the user has to act, if there is one.
func (i *Item) Page() (url, hint string) {
	for _, s := range i.Steps {
		if s.URL != "" {
			return s.URL, s.Hint
		}
	}
	return "", ""
}

type Catalog struct {
	Version string   `json:"version"`
	Groups  []string `json:"groups"`
	Items   []*Item  `json:"items"`
	byID    map[string]*Item
}

func (c *Catalog) Get(id string) *Item { return c.byID[id] }

// Load parses and checks the embedded catalog.
func Load() (*Catalog, error) { return Parse(raw) }

func Parse(b []byte) (*Catalog, error) {
	c := &Catalog{byID: map[string]*Item{}}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	for _, it := range c.Items {
		if c.byID[it.ID] != nil {
			return nil, fmt.Errorf("catalog: duplicate id %q", it.ID)
		}
		c.byID[it.ID] = it
	}
	for _, it := range c.Items {
		if err := c.check(it); err != nil {
			return nil, fmt.Errorf("catalog: %s: %w", it.ID, err)
		}
	}
	return c, nil
}

func (c *Catalog) check(it *Item) error {
	if it.Name == "" || len(it.Steps) == 0 {
		return fmt.Errorf("needs a name and at least one step")
	}
	switch it.Arch {
	case Native, Emulated, Unverified:
	default:
		return fmt.Errorf("unknown arch %q", it.Arch)
	}
	for _, id := range append(append([]string{}, it.Needs...), it.After...) {
		if c.byID[id] == nil {
			return fmt.Errorf("refers to unknown item %q", id)
		}
	}
	if it.Detect != nil && (it.Detect.Type == "" || len(it.Detect.Values) == 0) {
		return fmt.Errorf("incomplete detection")
	}
	if len(it.Remove) > 0 && it.Detect == nil {
		return fmt.Errorf("can be removed but not detected")
	}
	for _, s := range append(append([]Step{}, it.Steps...), it.Remove...) {
		ok := false
		switch s.Type {
		case "winget", "winget-remove":
			ok = s.ID != ""
		case "download":
			ok = s.URL != ""
		case "page":
			ok = s.URL != ""
		case "archive":
			ok = s.URL != "" && s.Dest != ""
		case "github":
			_, err := regexp.Compile(s.Match)
			ok = err == nil && s.Match != "" && s.Repo != ""
		case "registry-remove":
			_, err := regexp.Compile(s.Match)
			ok = err == nil && s.Match != ""
		case "delete":
			ok = len(s.Paths) > 0
		case "ps", "wsl":
			ok = s.Script != ""
		case "docker":
			ok = s.Image != ""
		case "builtin":
			ok = s.Name == "driver-check" || s.Name == "wsl-install" || s.Name == "wsl-user"
		}
		if !ok {
			return fmt.Errorf("bad %q step", s.Type)
		}
	}
	return nil
}
