// Package catalog holds the embedded list of applications the installer knows.
package catalog

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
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

// Index rebuilds the lookup by id after Items changed.
func (c *Catalog) Index() {
	c.byID = make(map[string]*Item, len(c.Items))
	for _, it := range c.Items {
		if c.byID[it.ID] == nil {
			c.byID[it.ID] = it
		}
	}
}

// Default is the list built into this version of Dots RTX.
func Default() []byte { return raw }

// Load parses and checks the built-in list.
func Load() (*Catalog, error) { return Parse(raw) }

// Parse reads a list and fails on the first problem.
func Parse(b []byte) (*Catalog, error) {
	c, problems, err := ParseLoose(b)
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("catalog: %s", problems[0])
	}
	return c, nil
}

// Problem is one thing wrong with an application in the list. ID is empty
// when it is about the whole file.
type Problem struct {
	ID  string
	Msg string
}

func (p Problem) String() string {
	if p.ID == "" {
		return p.Msg
	}
	return p.ID + ": " + p.Msg
}

// SyntaxError says where a file stops being readable JSON.
type SyntaxError struct {
	Line, Col int
	Msg       string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Col, e.Msg)
}

// ParseLoose reads every application it can and lists what is wrong, so
// the editor can show and fix it. The error is set only when the file is not
// readable at all.
func ParseLoose(b []byte) (*Catalog, []Problem, error) {
	c := &Catalog{}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, nil, syntaxError(b, err)
	}
	c.Index()
	problems := unknownFields(b)
	return c, append(problems, c.Problems()...), nil
}

func syntaxError(b []byte, err error) error {
	off := int64(-1)
	var se *json.SyntaxError
	var te *json.UnmarshalTypeError
	msg := err.Error()
	switch {
	case errors.As(err, &se):
		off = se.Offset - 1
	case errors.As(err, &te):
		off = te.Offset
		msg = fmt.Sprintf("%q should be %s, not %s", te.Field, te.Type, te.Value)
	}
	if off < 0 {
		return &SyntaxError{Line: 1, Col: 1, Msg: msg}
	}
	line, col := 1, 1
	for _, r := range string(b[:min(int(off), len(b))]) {
		if r == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return &SyntaxError{Line: line, Col: col, Msg: strings.TrimPrefix(msg, "json: ")}
}

// known lists the JSON names a struct accepts.
func known(v any) map[string]bool {
	m := map[string]bool{}
	t := reflect.TypeOf(v)
	for i := 0; i < t.NumField(); i++ {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name != "" && name != "-" {
			m[name] = true
		}
	}
	return m
}

// unknownFields finds names the app would silently ignore, which are
// usually typos.
func unknownFields(b []byte) []Problem {
	var doc struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &doc) != nil || json.Unmarshal(b, &top) != nil {
		return nil
	}
	var out []Problem
	for _, k := range sortedKeys(top) {
		if !known(Catalog{})[k] {
			out = append(out, Problem{"", fmt.Sprintf("unknown setting %q at the top of the file", k)})
		}
	}
	itemKeys, stepKeys, detectKeys := known(Item{}), known(Step{}), known(Detect{})
	for _, it := range doc.Items {
		var id string
		json.Unmarshal(it["id"], &id)
		for _, k := range sortedKeys(it) {
			if !itemKeys[k] {
				out = append(out, Problem{id, fmt.Sprintf("unknown setting %q", k)})
			}
		}
		for _, list := range []string{"steps", "remove"} {
			var steps []map[string]json.RawMessage
			json.Unmarshal(it[list], &steps)
			for _, s := range steps {
				for _, k := range sortedKeys(s) {
					if !stepKeys[k] {
						out = append(out, Problem{id, fmt.Sprintf("unknown setting %q in a step", k)})
					}
				}
			}
		}
		var d map[string]json.RawMessage
		json.Unmarshal(it["detect"], &d)
		for _, k := range sortedKeys(d) {
			if !detectKeys[k] {
				out = append(out, Problem{id, fmt.Sprintf("unknown setting %q in detect", k)})
			}
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	var k []string
	for s := range m {
		k = append(k, s)
	}
	sort.Strings(k)
	return k
}

// Problems checks the whole list: ids, groups and every application.
func (c *Catalog) Problems() []Problem {
	var out []Problem
	if len(c.Items) == 0 {
		out = append(out, Problem{"", "the list has no applications"})
	}
	groups := map[string]bool{}
	for _, g := range c.Groups {
		if strings.TrimSpace(g) == "" || groups[g] {
			out = append(out, Problem{"", fmt.Sprintf("group %q is empty or listed twice", g)})
		}
		groups[g] = true
	}
	seen := map[string]bool{}
	for _, it := range c.Items {
		if seen[it.ID] {
			out = append(out, Problem{it.ID, "another application has the same id"})
		}
		seen[it.ID] = true
		if err := c.Check(it); err != nil {
			out = append(out, Problem{it.ID, err.Error()})
		}
	}
	return out
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// DetectTypes are the ways Dots RTX can tell an application is installed.
var DetectTypes = []string{"winget", "registry", "path", "command", "steam", "pip", "uv", "cargo", "npm", "gem", "vscode", "docker", "apt", "wsl", "distro", "driver"}

// StepTypes are the kinds of step, for installing and for removing.
var StepTypes = []string{"winget", "download", "archive", "github", "ps", "wsl", "docker", "page", "builtin", "winget-remove", "registry-remove", "delete"}

// Builtins are the steps written into Dots RTX itself.
var Builtins = []string{"driver-check", "wsl-install", "wsl-user"}

// Check reports the first thing wrong with one application.
func (c *Catalog) Check(it *Item) error {
	if !idPattern.MatchString(it.ID) {
		return fmt.Errorf("the id must use lower-case letters, digits, dots, dashes or underscores")
	}
	if strings.TrimSpace(it.Name) == "" {
		return fmt.Errorf("needs a name")
	}
	if len(it.Steps) == 0 {
		return fmt.Errorf("needs at least one install step")
	}
	if !slices.Contains(c.Groups, it.Group) {
		return fmt.Errorf("group %q is not in the list of groups", it.Group)
	}
	if it.Target != "windows" && it.Target != "wsl" {
		return fmt.Errorf("target must be windows or wsl, not %q", it.Target)
	}
	switch it.Arch {
	case Native, Emulated, Unverified:
	default:
		return fmt.Errorf("unknown arch %q", it.Arch)
	}
	if it.Admin != "" && it.Admin != "required" && it.Admin != "forbidden" {
		return fmt.Errorf("admin must be required, forbidden or empty, not %q", it.Admin)
	}
	for _, id := range append(append([]string{}, it.Needs...), it.After...) {
		if c.byID[id] == nil {
			return fmt.Errorf("refers to unknown application %q", id)
		}
		if id == it.ID {
			return fmt.Errorf("cannot need itself")
		}
	}
	if it.Detect != nil {
		if it.Detect.Type == "" || len(it.Detect.Values) == 0 {
			return fmt.Errorf("incomplete detection")
		}
		if !slices.Contains(DetectTypes, it.Detect.Type) {
			return fmt.Errorf("unknown detection type %q", it.Detect.Type)
		}
		if it.Detect.Type == "registry" {
			for _, v := range it.Detect.Values {
				if _, err := regexp.Compile(v); err != nil {
					return fmt.Errorf("detection pattern %q is not a valid regular expression", v)
				}
			}
		}
	}
	if len(it.Remove) > 0 && it.Detect == nil {
		return fmt.Errorf("can be removed but not detected")
	}
	for _, s := range append(append([]Step{}, it.Steps...), it.Remove...) {
		if err := CheckStep(s); err != nil {
			return err
		}
	}
	return nil
}

// CheckStep reports whether a step has what its type needs.
func CheckStep(s Step) error {
	ok := false
	switch s.Type {
	case "winget", "winget-remove":
		ok = s.ID != ""
	case "download", "page":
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
		ok = strings.TrimSpace(s.Script) != ""
	case "docker":
		ok = s.Image != ""
	case "builtin":
		ok = slices.Contains(Builtins, s.Name)
	default:
		return fmt.Errorf("unknown step type %q", s.Type)
	}
	if !ok {
		return fmt.Errorf("the %q step is missing %s", s.Type, StepNeeds[s.Type])
	}
	return nil
}

// StepNeeds says, in words, what each step type must have.
var StepNeeds = map[string]string{
	"winget": "the winget id", "winget-remove": "the winget id", "download": "the URL", "page": "the URL",
	"archive": "the URL or the folder", "github": "the repository or a valid file pattern",
	"registry-remove": "a valid name pattern", "delete": "the paths", "ps": "the script", "wsl": "the script",
	"docker": "the image", "builtin": "one of " + strings.Join(Builtins, ", "),
}

// Marshal writes the list the way it is stored.
func (c *Catalog) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // scripts use & and > a lot; keep them readable
	enc.SetIndent("", " ")
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
