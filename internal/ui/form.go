package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

type fieldKind int

const (
	fText   fieldKind = iota
	fChoice           // ←→ picks one of options
	fBool             // Space switches it
	fLines            // Enter opens a text area, one entry per line
	fSteps            // Enter opens the list of steps
	fButton           // Enter presses it
)

type field struct {
	kind   fieldKind
	key    string
	label  string
	help   string
	input  textinput.Model
	opts   []string // fChoice: stored values
	names  []string // fChoice: what is shown, same order as opts
	at     int
	on     bool
	lines  string
	steps  []catalog.Step
	remove bool // fSteps: these are removal steps
	hidden func(f *form) bool
}

// form is a list of fields the user moves through with the arrows.
type form struct {
	title  string
	fields []*field
	at     int
	top    int
	area   *textarea.Model // open while a fLines field is edited
	areaOf *field
}

func newInput(value string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.CharLimit = 0
	in.TextStyle = sText
	in.Cursor.Style = sKey
	in.Cursor.SetMode(cursor.CursorStatic)
	in.SetValue(value)
	in.Blur()
	return in
}

func textField(key, label, help, value string) *field {
	return &field{kind: fText, key: key, label: label, help: help, input: newInput(value)}
}

func choiceField(key, label, help string, opts, names []string, value string) *field {
	f := &field{kind: fChoice, key: key, label: label, help: help, opts: opts, names: names}
	if names == nil {
		f.names = opts
	}
	for i, o := range opts {
		if o == value {
			f.at = i
		}
	}
	return f
}

func boolField(key, label, help string, on bool) *field {
	return &field{kind: fBool, key: key, label: label, help: help, on: on}
}

func linesField(key, label, help string, lines []string) *field {
	return &field{kind: fLines, key: key, label: label, help: help, lines: strings.Join(lines, "\n")}
}

func (fm *form) get(key string) *field {
	for _, f := range fm.fields {
		if f.key == key {
			return f
		}
	}
	return nil
}

func (fm *form) text(key string) string {
	if f := fm.get(key); f != nil {
		return strings.TrimSpace(f.input.Value())
	}
	return ""
}

func (fm *form) choice(key string) string {
	if f := fm.get(key); f != nil && len(f.opts) > 0 {
		return f.opts[f.at]
	}
	return ""
}

func (f *field) list() []string {
	var out []string
	for _, l := range strings.Split(f.lines, "\n") {
		if l = strings.TrimRight(l, " \t\r"); strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func (fm *form) visible() []*field {
	var out []*field
	for _, f := range fm.fields {
		if f.hidden == nil || !f.hidden(fm) {
			out = append(out, f)
		}
	}
	return out
}

func (fm *form) current() *field {
	v := fm.visible()
	fm.at = max(0, min(fm.at, len(v)-1))
	return v[fm.at]
}

func (fm *form) focus() {
	for _, f := range fm.fields {
		f.input.Blur()
	}
	if f := fm.current(); f.kind == fText {
		f.input.Focus()
		f.input.CursorEnd()
	}
}

// key handles one key. It reports what happened: "" when nothing else needs
// doing, "open" for a steps field, "press" for a button, "changed" when a
// choice moved.
func (fm *form) key(msg tea.KeyMsg, w, h int) string {
	k := msg.String()
	if fm.area != nil {
		if k == "esc" || k == "ctrl+s" {
			fm.areaOf.lines = fm.area.Value()
			fm.area, fm.areaOf = nil, nil
			return ""
		}
		a, _ := fm.area.Update(msg)
		fm.area = &a
		return ""
	}
	f := fm.current()
	n := len(fm.visible())
	switch k {
	case "up", "shift+tab":
		fm.at = (fm.at + n - 1) % n
		fm.focus()
		return ""
	case "down", "tab":
		fm.at = (fm.at + 1) % n
		fm.focus()
		return ""
	}
	switch f.kind {
	case fText:
		if k == "enter" {
			fm.at = (fm.at + 1) % n
			fm.focus()
			return ""
		}
		f.input, _ = f.input.Update(msg)
	case fChoice:
		switch k {
		case "left", "h":
			f.at = (f.at + len(f.opts) - 1) % len(f.opts)
			return "changed"
		case "right", "l", " ":
			f.at = (f.at + 1) % len(f.opts)
			return "changed"
		case "enter":
			fm.at = (fm.at + 1) % n
			fm.focus()
		}
	case fBool:
		switch k {
		case " ", "left", "right", "h", "l":
			f.on = !f.on
		case "enter":
			fm.at = (fm.at + 1) % n
			fm.focus()
		}
	case fLines:
		if k == "enter" {
			a := textarea.New()
			a.CharLimit = 0
			a.ShowLineNumbers = true
			a.Prompt = ""
			a.Cursor.SetMode(cursor.CursorStatic)
			a.SetWidth(max(20, w-6))
			a.SetHeight(max(3, h-4))
			a.SetValue(f.lines)
			a.Focus()
			fm.area, fm.areaOf = &a, f
		}
	case fSteps:
		if k == "enter" {
			return "open"
		}
	case fButton:
		if k == "enter" || k == " " {
			return "press"
		}
	}
	return ""
}

func (fm *form) view(w, h int) []string {
	if fm.area != nil {
		out := []string{"  " + sTitle.Render(fm.areaOf.label) + "  " + sDim.Render("one entry per line"), ""}
		for _, l := range strings.Split(fm.area.View(), "\n") {
			out = append(out, "  "+l)
		}
		return out
	}
	vis := fm.visible()
	lw := 22
	var rows []string
	for i, f := range vis {
		label := fit(f.label, lw)
		mark := "    "
		if i == fm.at {
			mark = "  " + sKey.Render("▌ ")
			label = sBold.Render(label)
		} else {
			label = sGray.Render(label)
		}
		vw := max(10, w-lw-8)
		if f.kind == fText {
			f.input.Width = vw
		}
		rows = append(rows, mark+label+fm.value(f, i == fm.at, vw))
	}
	helpLines := wrap(fm.current().help, w-6)
	room := max(3, h-len(helpLines)-1)
	if fm.at < fm.top {
		fm.top = fm.at
	}
	if fm.at >= fm.top+room {
		fm.top = fm.at - room + 1
	}
	fm.top = max(0, min(fm.top, len(rows)-room))
	out := rows[fm.top:min(len(rows), fm.top+room)]
	for len(out) < room {
		out = append(out, "")
	}
	out = append(out, "")
	for _, l := range helpLines {
		out = append(out, "  "+sInfo.Render(l))
	}
	return out
}

func (fm *form) value(f *field, focused bool, w int) string {
	switch f.kind {
	case fText:
		if focused {
			return f.input.View()
		}
		if v := f.input.Value(); v != "" {
			return sText.Render(cut(v, w))
		}
		return sDim.Render("empty")
	case fChoice:
		v := f.names[f.at]
		if focused {
			return sKey.Render("‹ ") + sBold.Render(v) + sKey.Render(" ›")
		}
		return sText.Render(v)
	case fBool:
		if f.on {
			return sGreen.Render("[x] ") + sText.Render("Yes")
		}
		return sDim.Render("[ ] ") + sText.Render("No")
	case fLines:
		l := f.list()
		if len(l) == 0 {
			return sDim.Render("empty, Enter to write")
		}
		more := ""
		if len(l) > 1 {
			more = sDim.Render(fmt.Sprintf("  +%d more lines", len(l)-1))
		}
		return sText.Render(cut(l[0], w-18)) + more
	case fSteps:
		if len(f.steps) == 0 {
			return sDim.Render("none, Enter to add")
		}
		return sText.Render(cut(plural(len(f.steps), "step", "steps")+": "+stepSummary(f.steps[0]), w))
	case fButton:
		if focused {
			return sPill.Render(f.help)
		}
		return buttonText(f.help)
	}
	return ""
}

func buttonText(s string) string { return sText.Render("[ " + s + " ]") }

// stepSummary describes one step in a few words.
func stepSummary(s catalog.Step) string {
	what := ""
	switch s.Type {
	case "winget", "winget-remove":
		what = s.ID
	case "download", "archive", "page":
		what = s.URL
	case "github":
		what = s.Repo
	case "registry-remove":
		what = s.Match
	case "docker":
		what = s.Image
	case "builtin":
		what = s.Name
	case "delete":
		what = strings.Join(s.Paths, ", ")
	case "ps", "wsl":
		what, _, _ = strings.Cut(strings.TrimSpace(s.Script), "\n")
	}
	return strings.TrimSpace(stepNames[s.Type] + "  " + what)
}

var stepNames = map[string]string{
	"winget": "winget", "download": "Download and run", "archive": "Download and unpack", "github": "GitHub release",
	"ps": "PowerShell", "wsl": "Ubuntu shell", "docker": "Docker image", "page": "Open a page", "builtin": "Built in",
	"winget-remove": "winget uninstall", "registry-remove": "Windows uninstaller", "delete": "Delete files",
}
