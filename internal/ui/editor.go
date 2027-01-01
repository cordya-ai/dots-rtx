package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

// The editor changes apps.json through forms, so nobody has to write JSON.

type edScreen int

const (
	edList   edScreen = iota // every application
	edItem                   // one application
	edSteps                  // the install or remove steps of it
	edStep                   // one step
	edBroken                 // the file is not readable JSON
)

type editor struct {
	at       edScreen
	cat      *catalog.Catalog
	problems []catalog.Problem
	broken   error
	dirty    bool // the file must be written again before leaving
	changed  bool // the list differs from the one Dots RTX started with
	menu     int  // edBroken

	rows   []*catalog.Item
	cursor int
	top    int
	query  string
	typing bool

	orig  *catalog.Item // the application being edited, nil when new
	item  *form
	steps *field // the steps field open in edSteps
	sCur  int
	sAt   int // the step being edited, -1 when new
	step  *form
}

func (m *Model) openEditor() {
	e := &editor{at: edList}
	if m.cfgErr != nil {
		e.at, e.broken = edBroken, m.cfgErr
	} else {
		b, err := m.cat.Marshal()
		if err == nil {
			e.cat, _, err = catalog.ParseLoose(b)
		}
		if err != nil {
			m.note = "Could not open the list: " + err.Error()
			return
		}
		e.problems = e.cat.Problems()
		e.dirty = len(m.cfgProbs) > 0
	}
	m.ed, m.screen, m.modal = e, editing, nil
	e.build()
}

func (e *editor) build() {
	if e.cat == nil {
		return
	}
	at := ""
	if e.cursor < len(e.rows) {
		at = e.rows[e.cursor].ID
	}
	q := strings.ToLower(e.query)
	e.rows = nil
	for _, it := range e.cat.Items {
		if q == "" || strings.Contains(strings.ToLower(it.Name+" "+it.ID+" "+it.Group), q) {
			e.rows = append(e.rows, it)
		}
	}
	e.cursor = min(e.cursor, max(0, len(e.rows)-1))
	for i, it := range e.rows {
		if it.ID == at {
			e.cursor = i
		}
	}
}

func (e *editor) problemOf(id string) string {
	for _, p := range e.problems {
		if p.ID == id {
			return p.Msg
		}
	}
	return ""
}

// save writes the list to apps.json and checks it again.
func (m *Model) edSave() {
	e := m.ed
	e.cat.Index()
	e.problems = e.cat.Problems()
	if err := e.cat.Save(m.cfgPath); err != nil {
		m.note = "Could not save " + m.cfgPath + ": " + err.Error()
		return
	}
	e.dirty, e.changed = false, true
	e.build()
}

// leave goes back to the main menu with the edited list, if it is sound.
func (m *Model) edLeave() tea.Cmd {
	e := m.ed
	if n := len(e.problems); n > 0 {
		m.note = fmt.Sprintf("Fix %s first, or press q to quit.", plural(n, "problem", "problems"))
		return nil
	}
	if e.dirty {
		m.edSave()
		if e.dirty {
			return nil
		}
	}
	m.ed, m.screen = nil, home
	if !e.changed && m.ready() {
		return nil
	}
	b, err := e.cat.Marshal()
	var c *catalog.Catalog
	if err == nil {
		c, err = catalog.Parse(b)
	}
	if err != nil {
		m.note = err.Error()
		return nil
	}
	m.useCatalog(c)
	return m.scan()
}

func (m *Model) edKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	e := m.ed
	k := msg.String()
	if k == "ctrl+c" {
		return m, tea.Quit
	}
	switch e.at {
	case edBroken:
		return m.brokenKey(k)
	case edList:
		return m.edListKey(msg)
	case edItem:
		return m.edItemKey(msg)
	case edSteps:
		return m.edStepsKey(k)
	case edStep:
		return m.edStepKey(msg)
	}
	return m, nil
}

// --- the file cannot be read

var brokenChoices = []choice{
	{"restore", "Restore the built-in list", "Your file is kept next to it as apps.json.broken"},
	{"reload", "Read the file again", "After you fixed it in another editor"},
	{"quit", "Quit", ""},
}

func (m *Model) brokenKey(k string) (tea.Model, tea.Cmd) {
	e := m.ed
	switch k {
	case "up", "k":
		e.menu = (e.menu + len(brokenChoices) - 1) % len(brokenChoices)
	case "down", "j", "tab":
		e.menu = (e.menu + 1) % len(brokenChoices)
	case "q", "esc":
		return m, tea.Quit
	case "enter", " ":
		switch brokenChoices[e.menu].id {
		case "restore":
			if err := catalog.Restore(m.cfgPath, ".broken"); err != nil {
				m.note = err.Error()
				return m, nil
			}
			return m, m.reload()
		case "reload":
			return m, m.reload()
		case "quit":
			return m, tea.Quit
		}
	}
	return m, nil
}

// reload reads apps.json again and opens the editor on what it finds.
func (m *Model) reload() tea.Cmd {
	c, probs, err := catalog.ReadFile(m.cfgPath)
	m.cfgErr, m.cfgProbs = err, probs
	if err != nil {
		m.ed.broken = err
		m.note = "The file still cannot be read."
		return nil
	}
	m.cat = c
	m.openEditor()
	if len(probs) == 0 {
		return m.edLeave()
	}
	return nil
}

func (m *Model) brokenView(h int) []string {
	e := m.ed
	out := []string{"", "  " + sErr.Bold(true).Render("The configuration file is not readable"), "  " + sGray.Render(m.cfgPath), ""}
	for _, l := range wrap(e.broken.Error(), m.w-6) {
		out = append(out, "  "+sText.Render(l))
	}
	if se, ok := e.broken.(*catalog.SyntaxError); ok {
		if b, err := os.ReadFile(m.cfgPath); err == nil {
			lines := strings.Split(string(b), "\n")
			if se.Line-1 < len(lines) {
				out = append(out, "", "  "+sDim.Render(fmt.Sprintf("%5d  ", se.Line))+sWarn.Render(cut(strings.TrimRight(lines[se.Line-1], "\r"), m.w-12)))
			}
		}
	}
	out = append(out, "")
	for i, c := range brokenChoices {
		if i == e.menu {
			out = append(out, "  "+sKey.Render("▌ ")+sBold.Render(fit(c.title, 30))+sText.Render(c.hint))
		} else {
			out = append(out, "    "+sText.Render(fit(c.title, 30))+sDim.Render(c.hint))
		}
	}
	return out
}

// --- the list

func (m *Model) edListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	e := m.ed
	k := msg.String()
	if e.typing {
		switch k {
		case "enter", "esc":
			e.typing = false
			if k == "esc" {
				e.query = ""
			}
		case "backspace":
			if r := []rune(e.query); len(r) > 0 {
				e.query = string(r[:len(r)-1])
			}
		default:
			if msg.Type == tea.KeyRunes || k == " " {
				e.query += string(msg.Runes)
			}
		}
		e.build()
		return m, nil
	}
	switch k {
	case "up", "k":
		e.cursor = max(0, e.cursor-1)
	case "down", "j":
		e.cursor = min(len(e.rows)-1, e.cursor+1)
	case "pgup":
		e.cursor = max(0, e.cursor-10)
	case "pgdown":
		e.cursor = min(len(e.rows)-1, e.cursor+10)
	case "home":
		e.cursor = 0
	case "end":
		e.cursor = len(e.rows) - 1
	case "/":
		e.typing = true
	case "a", "n":
		m.edOpenItem(nil)
	case "enter", "e":
		if e.cursor < len(e.rows) {
			m.edOpenItem(e.rows[e.cursor])
		}
	case "d", "delete", "x":
		if e.cursor < len(e.rows) {
			m.edAskRemove(e.rows[e.cursor])
		}
	case "p":
		for i, it := range e.rows { // next application with a problem
			j := (e.cursor + 1 + i) % len(e.rows)
			if e.problemOf(e.rows[j].ID) != "" {
				e.cursor = j
				_ = it
				break
			}
		}
	case "R":
		m.modal = &modal{title: "Restore the built-in list", msg: "Replace your list with the one built into this version of Dots RTX?",
			detail: []string{"Your current file is kept as " + filepath.Base(m.cfgPath) + ".old"}, buttons: []string{"Restore", "Cancel"}, at: 1, esc: 1,
			act: func(m *Model, b int) tea.Cmd {
				if b != 0 {
					return nil
				}
				if err := catalog.Restore(m.cfgPath, ".old"); err != nil {
					m.note = err.Error()
					return nil
				}
				m.ed.changed = true
				return m.reload()
			}}
	case "esc", "backspace":
		return m, m.edLeave()
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) edListView(h int) []string {
	e := m.ed
	head := fmt.Sprintf("  %s  %s", sGray.Render(m.cfgPath), sText.Render(plural(len(e.cat.Items), "application", "applications")))
	out := []string{head}
	if e.typing || e.query != "" {
		c := ""
		if e.typing {
			c = sKey.Render("▏")
		}
		out = append(out, "  "+sKey.Render("/ ")+sText.Render(e.query)+c+sDim.Render(fmt.Sprintf("   %d shown", len(e.rows))))
	}
	if n := len(e.problems); n > 0 {
		out = append(out, "  "+sErr.Bold(true).Render(plural(n, "problem", "problems")+" to fix before Dots RTX can use the list.")+sGray.Render(" p jumps to the next one"))
		for i, p := range e.problems {
			if i == 2 {
				break
			}
			out = append(out, "  "+sErr.Render("✗ "+p.String()))
		}
	}
	out = append(out, "")
	room := max(1, h-len(out))
	if e.cursor < e.top {
		e.top = e.cursor
	}
	if e.cursor >= e.top+room {
		e.top = e.cursor - room + 1
	}
	e.top = max(0, min(e.top, len(e.rows)-room))
	if len(e.rows) == 0 {
		return append(out, "   "+sGray.Render("Nothing matches. Press a to add an application."))
	}
	nw := max(16, min(36, m.w/3))
	for i := e.top; i < min(len(e.rows), e.top+room); i++ {
		it := e.rows[i]
		mark := "   "
		name := sText.Render(fit(it.Name, nw))
		if i == e.cursor {
			mark = " " + sKey.Render("▌ ")
			name = sBold.Render(fit(it.Name, nw))
		}
		where := "Windows"
		if it.Target == "wsl" {
			where = "Ubuntu "
		}
		l := mark + name + " " + archTag(it.Arch) + "  " + sGray.Render(where) + "  " + sDim.Render(it.Group)
		if p := e.problemOf(it.ID); p != "" {
			l = mark + sErr.Render("✗ ") + name + " " + sErr.Render(p)
		}
		out = append(out, l)
	}
	return out
}

func (m *Model) edAskRemove(it *catalog.Item) {
	var users []string
	for _, o := range m.ed.cat.Items {
		if slices.Contains(o.Needs, it.ID) || slices.Contains(o.After, it.ID) {
			users = append(users, o.Name)
		}
	}
	d := &modal{title: "Remove from the list", msg: "Remove " + it.Name + " from the list of applications?",
		buttons: []string{"Remove", "Cancel"}, at: 1, esc: 1,
		act: func(m *Model, b int) tea.Cmd {
			if b == 0 {
				m.edRemove(it)
			}
			return nil
		}}
	d.detail = []string{"This only changes the list. If it is installed, it stays installed."}
	if len(users) > 0 {
		d.detail = append(d.detail, "These need it, and will no longer ask for it: "+strings.Join(users, ", ")+".")
	}
	m.modal = d
}

func (m *Model) edRemove(it *catalog.Item) {
	e := m.ed
	var items []*catalog.Item
	for _, o := range e.cat.Items {
		if o == it {
			continue
		}
		o.Needs = slices.DeleteFunc(o.Needs, func(s string) bool { return s == it.ID })
		o.After = slices.DeleteFunc(o.After, func(s string) bool { return s == it.ID })
		items = append(items, o)
	}
	e.cat.Items = items
	m.edSave()
	m.note = it.Name + " was removed from the list."
}

// --- one application

const newGroup = "+ new group"

var (
	adminOpts  = []string{"", "required", "forbidden"}
	adminNames = []string{"Either way", "Required", "Must not be administrator"}
)

func (m *Model) edOpenItem(it *catalog.Item) {
	e := m.ed
	e.orig = it
	title := "New application"
	if it == nil {
		group := ""
		if len(e.cat.Groups) > 0 {
			group = e.cat.Groups[0]
		}
		it = &catalog.Item{Group: group, Target: "windows", Arch: catalog.Native, Steps: []catalog.Step{{Type: "winget"}}}
	} else {
		title = it.Name
	}
	groups := append(append([]string{}, e.cat.Groups...), newGroup)
	detectOpts := append([]string{""}, catalog.DetectTypes...)
	detectNames := append([]string{"Not detected"}, catalog.DetectTypes...)
	d, values := "", []string(nil)
	if it.Detect != nil {
		d, values = it.Detect.Type, it.Detect.Values
	}
	f := &form{title: title, fields: []*field{
		textField("name", "Name", "What the list shows, for example Visual Studio Code.", it.Name),
		textField("id", "Id", "A short unique name: lower-case letters, digits, dots and dashes. Left empty, it is made from the name. Other applications use it to say they need this one.", it.ID),
		choiceField("group", "Group", "←→ picks the group it is listed in, or a new one.", groups, nil, it.Group),
		textField("newgroup", "New group name", "The name of the new group. It is added at the end of the list.", ""),
		choiceField("target", "Runs in", "←→ picks where it is installed.", []string{"windows", "wsl"}, []string{"Windows", "Ubuntu (WSL 2)"}, it.Target),
		choiceField("arch", "Architecture", "Native ARM64 installs first, emulated second, not verified last.", []string{"native", "emulated", "unverified"}, []string{"Native ARM64", "Emulated", "Not verified"}, string(it.Arch)),
		boolField("default", "Recommended", "Recommended applications are selected when Dots RTX opens.", it.Default),
		choiceField("admin", "Administrator", "Whether the installer needs administrator rights.", adminOpts, adminNames, it.Admin),
		textField("note", "Note", "Optional. Shown next to the application in the list.", it.Note),
		textField("needs", "Needs", "Ids of applications that must be installed first, separated by spaces or commas. For example: rustup llvm", strings.Join(it.Needs, " ")),
		{kind: fSteps, key: "steps", label: "Install steps", help: "Enter opens the steps that install it. They run in order.", steps: slices.Clone(it.Steps)},
		choiceField("detect", "Detect by", "How Dots RTX tells it is installed. winget, registry (name in Installed apps), path (a file), command (a program on the PATH), pip, npm, cargo and others.", detectOpts, detectNames, d),
		linesField("values", "Detect values", "One per line: the winget id, the registry name pattern, the file path, the command or the package name.", values),
		{kind: fSteps, key: "remove", label: "Remove steps", remove: true, help: "Enter opens the steps that uninstall it. Without any, it cannot be uninstalled from Dots RTX.", steps: slices.Clone(it.Remove)},
		{kind: fButton, key: "save", label: "", help: "Save"},
	}}
	f.get("newgroup").hidden = func(f *form) bool { return f.choice("group") != newGroup }
	f.get("values").hidden = func(f *form) bool { return f.choice("detect") == "" }
	f.focus()
	e.item, e.at = f, edItem
}

var notID = regexp.MustCompile(`[^a-z0-9]+`)

// formItem is the application the form describes, built on base so the
// settings the form does not show are kept.
func (e *editor) formItem(base *catalog.Item) *catalog.Item {
	f := e.item
	it := &catalog.Item{}
	if base != nil {
		c := *base
		it = &c
	}
	it.Name = f.text("name")
	it.ID = f.text("id")
	if it.ID == "" {
		it.ID = strings.Trim(notID.ReplaceAllString(strings.ToLower(it.Name), "-"), "-")
	}
	it.Group = f.choice("group")
	if it.Group == newGroup {
		it.Group = f.text("newgroup")
	}
	it.Target = f.choice("target")
	it.Arch = catalog.Arch(f.choice("arch"))
	it.Default = f.get("default").on
	it.Admin = f.choice("admin")
	it.Note = f.text("note")
	it.Needs = strings.FieldsFunc(f.text("needs"), func(r rune) bool { return r == ',' || r == ' ' || r == ';' })
	it.Steps = f.get("steps").steps
	it.Remove = f.get("remove").steps
	it.Detect = nil
	if d := f.choice("detect"); d != "" {
		it.Detect = &catalog.Detect{Type: d, Values: f.get("values").list()}
	}
	return it
}

func same(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func (m *Model) edItemKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	e := m.ed
	k := msg.String()
	if e.item.area == nil {
		switch k {
		case "ctrl+s":
			m.edSaveItem()
			return m, nil
		case "esc":
			before := e.orig
			if before == nil {
				before = &catalog.Item{}
			}
			if same(e.formItem(e.orig), before) || (e.orig == nil && e.item.text("name") == "") {
				e.at = edList
				return m, nil
			}
			m.modal = &modal{title: "Unsaved changes", msg: "Leave without saving your changes?", buttons: []string{"Discard", "Keep editing"}, at: 1, esc: 1,
				act: func(m *Model, b int) tea.Cmd {
					if b == 0 {
						m.ed.at = edList
					}
					return nil
				}}
			return m, nil
		}
	}
	switch e.item.key(msg, m.w, m.bodyHeight()) {
	case "open":
		e.steps, e.sCur, e.at = e.item.current(), 0, edSteps
	case "press":
		m.edSaveItem()
	}
	return m, nil
}

func (m *Model) edSaveItem() {
	e := m.ed
	it := e.formItem(e.orig)
	if it.Group == "" {
		m.note = "Not saved: type a name for the new group."
		return
	}
	c := &catalog.Catalog{Version: e.cat.Version, Groups: slices.Clone(e.cat.Groups)}
	if !slices.Contains(c.Groups, it.Group) {
		c.Groups = append(c.Groups, it.Group)
	}
	renamed := e.orig != nil && e.orig.ID != it.ID
	for _, o := range e.cat.Items {
		if o == e.orig {
			c.Items = append(c.Items, it)
			continue
		}
		if o.ID == it.ID {
			m.note = "Not saved: " + o.Name + " already uses the id " + it.ID + "."
			return
		}
		c.Items = append(c.Items, o)
	}
	if e.orig == nil {
		c.Items = append(c.Items, it)
	}
	c.Index()
	if err := c.Check(it); err != nil {
		m.note = "Not saved: " + err.Error()
		return
	}
	if renamed { // keep the applications that need it pointing at it
		for _, o := range c.Items {
			for i, id := range o.Needs {
				if id == e.orig.ID {
					o.Needs[i] = it.ID
				}
			}
			for i, id := range o.After {
				if id == e.orig.ID {
					o.After[i] = it.ID
				}
			}
		}
	}
	e.cat = c
	e.query = ""
	m.edSave()
	for i, r := range e.rows {
		if r == it {
			e.cursor = i
		}
	}
	e.at = edList
	m.note = it.Name + " was saved to " + filepath.Base(m.cfgPath) + "."
}

// --- steps

func (m *Model) edStepsKey(k string) (tea.Model, tea.Cmd) {
	e := m.ed
	s := e.steps
	n := len(s.steps)
	switch k {
	case "up", "k":
		e.sCur = max(0, e.sCur-1)
	case "down", "j":
		e.sCur = min(n-1, e.sCur+1)
	case "shift+up", "K":
		if e.sCur > 0 {
			s.steps[e.sCur], s.steps[e.sCur-1] = s.steps[e.sCur-1], s.steps[e.sCur]
			e.sCur--
		}
	case "shift+down", "J":
		if e.sCur < n-1 {
			s.steps[e.sCur], s.steps[e.sCur+1] = s.steps[e.sCur+1], s.steps[e.sCur]
			e.sCur++
		}
	case "a", "n":
		t := "winget"
		if s.remove {
			t = "winget-remove"
		}
		m.edOpenStep(-1, catalog.Step{Type: t})
	case "enter", "e":
		if n > 0 {
			m.edOpenStep(e.sCur, s.steps[e.sCur])
		}
	case "d", "delete", "x":
		if n > 0 {
			s.steps = slices.Delete(s.steps, e.sCur, e.sCur+1)
			e.sCur = max(0, min(e.sCur, len(s.steps)-1))
		}
	case "esc", "backspace":
		e.at = edItem
	}
	return m, nil
}

func (m *Model) edStepsView(h int) []string {
	e := m.ed
	s := e.steps
	out := []string{"  " + sTitle.Render(s.label) + sGray.Render("  of "+e.item.title), ""}
	if len(s.steps) == 0 {
		return append(out, "   "+sGray.Render("No steps yet. Press a to add one."))
	}
	for i, st := range s.steps {
		mark := "   "
		l := sText.Render(cut(stepSummary(st), m.w-12))
		if i == e.sCur {
			mark = " " + sKey.Render("▌ ")
			l = sBold.Render(cut(stepSummary(st), m.w-12))
		}
		out = append(out, mark+sDim.Render(fmt.Sprintf("%2d  ", i+1))+l)
	}
	out = append(out, "")
	for _, l := range wrap("They run from top to bottom. If one fails, the rest do not run.", m.w-6) {
		out = append(out, "  "+sInfo.Render(l))
	}
	return out
}

// --- one step

// stepFields lists the settings each kind of step has, in the order shown.
var stepFields = map[string][]string{
	"winget":          {"id", "arch", "source", "override"},
	"winget-remove":   {"id", "source"},
	"download":        {"url", "md5", "args"},
	"archive":         {"url", "dest"},
	"github":          {"repo", "match", "args", "url"},
	"ps":              {"script", "lenient"},
	"wsl":             {"script", "root"},
	"docker":          {"image"},
	"page":            {"url", "hint"},
	"builtin":         {"name", "url", "hint"},
	"registry-remove": {"match"},
	"delete":          {"paths"},
}

var stepHelp = map[string]string{
	"winget":          "Installs a winget package.",
	"winget-remove":   "Uninstalls a winget package.",
	"download":        "Downloads an installer and runs it.",
	"archive":         "Downloads a zip file and unpacks it into a folder.",
	"github":          "Downloads a file from the latest release of a GitHub repository and runs it.",
	"ps":              "Runs PowerShell 7 commands.",
	"wsl":             "Runs Bash commands in Ubuntu.",
	"docker":          "Pulls a Docker image in Ubuntu.",
	"page":            "Opens a page so the person finishes by hand.",
	"builtin":         "A step written into Dots RTX.",
	"registry-remove": "Runs the uninstaller Windows lists in Installed apps.",
	"delete":          "Deletes files or folders.",
}

func (m *Model) edOpenStep(i int, s catalog.Step) {
	e := m.ed
	e.sAt = i
	e.step = stepForm(s)
	e.step.focus()
	e.at = edStep
}

func stepForm(s catalog.Step) *form {
	names := make([]string, len(catalog.StepTypes))
	for i, t := range catalog.StepTypes {
		names[i] = stepNames[t]
	}
	f := &form{title: "Step", fields: []*field{choiceField("type", "Kind", stepHelp[s.Type]+" ←→ picks another kind.", catalog.StepTypes, names, s.Type)}}
	url := "Address"
	if s.Type == "github" {
		url = "Fallback page"
	}
	match := "File pattern"
	matchHelp := "A regular expression for the name of the release file, for example ^tool-.*-arm64\\.msi$"
	if s.Type == "registry-remove" {
		match, matchHelp = "Name pattern", "A regular expression for the name in Installed apps, for example (?i)^calibre"
	}
	script := "PowerShell commands. They run in PowerShell 7, one after another."
	if s.Type == "wsl" {
		script = "Bash commands. They run in Ubuntu as your user."
	}
	for _, k := range stepFields[s.Type] {
		var fl *field
		switch k {
		case "id":
			fl = textField(k, "Package id", "The winget id, as winget search shows it. For example Microsoft.PowerShell", s.ID)
		case "arch":
			fl = textField(k, "Installer architecture", "arm64 or x64. Empty lets winget choose.", s.Arch)
		case "source":
			fl = textField(k, "Source", "winget or msstore. Empty means winget.", s.Source)
		case "override":
			fl = textField(k, "Installer arguments", "Replaces winget's own installer arguments. Usually empty.", s.Override)
		case "url":
			fl = textField(k, url, "The full address, starting with https://", s.URL)
		case "md5":
			fl = textField(k, "MD5", "Optional. The checksum the download must match.", s.MD5)
		case "args":
			fl = linesField(k, "Installer arguments", "One argument per line, passed to the installer. For example /S", s.Args)
		case "dest":
			fl = textField(k, "Folder", "Where it is unpacked. %NAME% is read from the environment, for example %LOCALAPPDATA%\\Programs\\Tool", s.Dest)
		case "repo":
			fl = textField(k, "Repository", "owner/name on GitHub, for example kovidgoyal/calibre", s.Repo)
		case "match":
			fl = textField(k, match, matchHelp, s.Match)
		case "script":
			fl = linesField(k, "Script", script, strings.Split(s.Script, "\n"))
		case "lenient":
			fl = boolField(k, "Ignore soft errors", "For vendor scripts that print errors but still work.", s.Lenient)
		case "root":
			fl = boolField(k, "Run as root", "Runs as root instead of your Ubuntu user.", s.Root)
		case "image":
			fl = textField(k, "Image", "The Docker image, for example nvcr.io/nvidia/pytorch:25.01-py3", s.Image)
		case "hint":
			fl = textField(k, "What to do there", "Shown to the person with the page, for example: Download and run the installer", s.Hint)
		case "name":
			fl = choiceField(k, "Built-in step", "One of the steps written into Dots RTX.", catalog.Builtins, nil, s.Name)
		case "paths":
			fl = linesField(k, "Paths", "One file or folder per line. %NAME% is read from the environment.", s.Paths)
		}
		f.fields = append(f.fields, fl)
	}
	f.fields = append(f.fields, &field{kind: fButton, key: "save", help: "Done"})
	return f
}

// formStep reads a step back from its form.
func formStep(f *form) catalog.Step {
	s := catalog.Step{Type: f.choice("type")}
	for _, fl := range f.fields {
		switch fl.key {
		case "id":
			s.ID = f.text("id")
		case "arch":
			s.Arch = f.text("arch")
		case "source":
			s.Source = f.text("source")
		case "override":
			s.Override = f.text("override")
		case "url":
			s.URL = f.text("url")
		case "md5":
			s.MD5 = f.text("md5")
		case "args":
			s.Args = fl.list()
		case "dest":
			s.Dest = f.text("dest")
		case "repo":
			s.Repo = f.text("repo")
		case "match":
			s.Match = f.text("match")
		case "script":
			s.Script = strings.TrimSpace(fl.lines)
		case "lenient":
			s.Lenient = fl.on
		case "root":
			s.Root = fl.on
		case "image":
			s.Image = f.text("image")
		case "hint":
			s.Hint = f.text("hint")
		case "name":
			s.Name = f.choice("name")
		case "paths":
			s.Paths = fl.list()
		}
	}
	return s
}

// carry keeps what was typed when the kind of step changes.
func carry(old catalog.Step, t string) catalog.Step {
	s := old
	s.Type = t
	if s.Type == "builtin" && s.Name == "" {
		s.Name = catalog.Builtins[0]
	}
	return s
}

func (m *Model) edStepKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	e := m.ed
	k := msg.String()
	if e.step.area == nil {
		switch k {
		case "esc":
			e.at = edSteps
			return m, nil
		case "ctrl+s":
			m.edSaveStep()
			return m, nil
		}
	}
	old := formStep(e.step)
	switch e.step.key(msg, m.w, m.bodyHeight()) {
	case "changed":
		if e.step.current().key == "type" {
			at := e.step.at
			e.step = stepForm(carry(old, e.step.choice("type")))
			e.step.at = at
			e.step.focus()
		}
	case "press":
		m.edSaveStep()
	}
	return m, nil
}

func (m *Model) edSaveStep() {
	e := m.ed
	s := formStep(e.step)
	if err := catalog.CheckStep(s); err != nil {
		m.note = "Not done: " + err.Error() + "."
		return
	}
	if e.sAt < 0 {
		e.steps.steps = append(e.steps.steps, s)
		e.sCur = len(e.steps.steps) - 1
	} else {
		e.steps.steps[e.sAt] = s
	}
	e.at = edSteps
}

// --- frame

func (m *Model) edTitle() string {
	e := m.ed
	switch e.at {
	case edBroken:
		return "Configuration file"
	case edItem:
		return "Edit   " + e.item.title
	case edSteps:
		return "Edit   " + e.item.title + "   " + e.steps.label
	case edStep:
		return "Edit   " + e.item.title + "   " + e.steps.label + "   step"
	}
	return "Application list"
}

func (m *Model) edKeys() []key {
	e := m.ed
	switch e.at {
	case edBroken:
		return []key{{"↑↓", "move"}, {"Enter", "choose"}, {"q", "quit"}}
	case edItem, edStep:
		if f := m.edForm(); f != nil && f.area != nil {
			return []key{{"Esc", "done"}, {"↑↓←→", "move"}, {"Enter", "new line"}}
		}
		done := "save"
		if e.at == edStep {
			done = "done"
		}
		return []key{{"↑↓", "field"}, {"←→", "change"}, {"Enter", "next or open"}, {"Ctrl+S", done}, {"Esc", "cancel"}}
	case edSteps:
		return []key{{"Enter", "edit"}, {"a", "add"}, {"d", "delete"}, {"⇧↑↓", "move"}, {"Esc", "back"}}
	}
	if e.typing {
		return []key{{"Enter", "done"}, {"Esc", "clear"}}
	}
	return []key{{"Enter", "edit"}, {"a", "add"}, {"d", "remove"}, {"/", "search"}, {"R", "restore built-in"}, {"Esc", "home"}, {"q", "quit"}}
}

func (m *Model) edForm() *form {
	switch m.ed.at {
	case edItem:
		return m.ed.item
	case edStep:
		return m.ed.step
	}
	return nil
}

func (m *Model) edView(h int) []string {
	e := m.ed
	switch e.at {
	case edBroken:
		return m.brokenView(h)
	case edList:
		return m.edListView(h)
	case edSteps:
		return m.edStepsView(h)
	}
	f := m.edForm()
	return append([]string{""}, f.view(m.w, h-1)...)
}
