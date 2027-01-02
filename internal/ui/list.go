package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

type filter struct {
	name string
	ok   func(*catalog.Item) bool
}

var filters = []filter{
	{"All", func(*catalog.Item) bool { return true }},
	{"Native ARM64", func(i *catalog.Item) bool { return i.Arch == catalog.Native }},
	{"Emulated", func(i *catalog.Item) bool { return i.Arch == catalog.Emulated }},
	{"Not verified", func(i *catalog.Item) bool { return i.Arch == catalog.Unverified }},
	{"Windows", func(i *catalog.Item) bool { return i.Target == "windows" }},
	{"Ubuntu", func(i *catalog.Item) bool { return i.Target == "wsl" }},
}

// list is the checkbox list behind the Install, Installed and Update views.
type list struct {
	remove   bool // the Installed view: pick what to uninstall
	update   bool // the Update view: pick what to update
	selected map[string]bool
	filter   int
	query    string
	typing   bool
	cursor   int // index into rows
	top      int
	rows     []row
}

type row struct {
	group string // set on headers
	item  *catalog.Item
}

func (l *list) build(m *Model) {
	at := ""
	if l.cursor < len(l.rows) && l.rows[l.cursor].item != nil {
		at = l.rows[l.cursor].item.ID
	}
	l.rows = nil
	q := strings.ToLower(l.query)
	for _, g := range m.cat.Groups {
		first := true
		for _, it := range m.cat.Items {
			if it.Group != g || !filters[l.filter].ok(it) || (l.remove && !m.has(it.ID)) || (l.update && !m.outdated(it)) {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(it.Name+" "+it.Vendor+" "+strings.Join(it.Covers, " ")), q) {
				continue
			}
			if first {
				l.rows = append(l.rows, row{group: g})
				first = false
			}
			l.rows = append(l.rows, row{item: it})
		}
	}
	l.cursor = 1
	for i, r := range l.rows {
		if r.item != nil && r.item.ID == at {
			l.cursor = i
		}
	}
	l.cursor = min(l.cursor, max(0, len(l.rows)-1))
}

// can reports whether an item may be picked in this view.
func (l *list) can(m *Model, it *catalog.Item) bool {
	if l.remove {
		return m.has(it.ID) && len(it.Remove) > 0
	}
	if l.update {
		return m.outdated(it)
	}
	return !m.has(it.ID)
}

func (m *Model) outdated(it *catalog.Item) bool {
	return m.has(it.ID) && m.newer[it.ID] != ""
}

// versions says what an update changes. The installed version may be unknown,
// and newer names the package when the application has several.
func versions(old, newer string) string {
	if old == "" || strings.Contains(newer, " ") {
		return "to " + newer
	}
	return old + " → " + newer
}

func (l *list) count(m *Model) int {
	n := 0
	for id, on := range l.selected {
		if it := m.cat.Get(id); on && it != nil && l.can(m, it) {
			n++
		}
	}
	return n
}

func (l *list) move(d int) {
	if len(l.rows) == 0 {
		return
	}
	step := 1
	if d < 0 {
		step = -1
	}
	i := max(0, min(len(l.rows)-1, l.cursor+d))
	for i >= 0 && i < len(l.rows) && l.rows[i].item == nil {
		i += step
	}
	if i < 0 {
		i, l.top = 1, 0
	}
	if i < len(l.rows) {
		l.cursor = i
	}
}

func (l *list) jump(d int) {
	for i := l.cursor + d; i >= 0 && i < len(l.rows)-1; i += d {
		if l.rows[i].item == nil && i+1 != l.cursor {
			l.cursor = i + 1
			return
		}
	}
}

func (l *list) current() *catalog.Item {
	if l.cursor < len(l.rows) {
		return l.rows[l.cursor].item
	}
	return nil
}

// key handles list keys and reports whether it used the key.
func (l *list) key(m *Model, k string, runes []rune) bool {
	if l.typing {
		switch k {
		case "enter", "down", "up":
			l.typing = false
		case "esc":
			l.typing, l.query = false, ""
		case "backspace":
			if r := []rune(l.query); len(r) > 0 {
				l.query = string(r[:len(r)-1])
			}
		default:
			l.query += string(runes)
		}
		l.build(m)
		return true
	}
	switch k {
	case "up", "k":
		l.move(-1)
	case "down", "j":
		l.move(1)
	case "pgup":
		l.move(-10)
	case "pgdown":
		l.move(10)
	case "home":
		l.top = 0
		l.move(-len(l.rows))
	case "end":
		l.move(len(l.rows))
	case "left", "h":
		l.jump(-1)
	case "right", "l":
		l.jump(1)
	case " ":
		if it := l.current(); it != nil && l.can(m, it) {
			l.selected[it.ID] = !l.selected[it.ID]
			l.move(1)
		}
	case "a": // everything shown, or nothing if it is all on already
		on := false
		for _, r := range l.rows {
			on = on || (r.item != nil && l.can(m, r.item) && !l.selected[r.item.ID])
		}
		for _, r := range l.rows {
			if r.item != nil && l.can(m, r.item) {
				l.selected[r.item.ID] = on
			}
		}
	case "n":
		clear(l.selected)
	case "d":
		if l.remove || l.update {
			return false
		}
		clear(l.selected)
		for _, it := range m.cat.Items {
			l.selected[it.ID] = it.Default
		}
	case "f":
		l.filter = (l.filter + 1) % len(filters)
		l.build(m)
	case "F":
		l.filter = (l.filter + len(filters) - 1) % len(filters)
		l.build(m)
	case "/":
		l.typing = true
	case "esc":
		if l.query == "" {
			return false
		}
		l.query = ""
		l.build(m)
	default:
		return false
	}
	return true
}

func (l *list) view(m *Model, w, h int) []string {
	var head string
	for i, f := range filters {
		if i == l.filter {
			head += sPill.Render(f.name) + " "
		} else {
			head += sGray.Render(" "+f.name+" ") + " "
		}
	}
	if l.typing {
		head = sKey.Render(" Search: ") + sText.Render(l.query) + sGreen.Render("▏")
	} else if l.query != "" {
		head = sKey.Render(" Search: ") + sText.Render(l.query) + sDim.Render("  esc clears it")
	}
	out := []string{" " + head, ""}
	h -= 2

	side := 0
	if w >= 96 {
		side = min(46, w*2/5)
	} else {
		h -= 5
	}
	lw := w - side - 1
	if side > 0 {
		lw--
	}

	if len(l.rows) == 0 {
		what := "Nothing matches."
		if l.remove && l.query == "" && l.filter == 0 {
			what = "None of the applications in the catalog is installed yet."
		}
		if l.update && l.query == "" && l.filter == 0 {
			what = "No newer versions found for the applications Dots RTX can update."
		}
		if m.scanning || (l.update && m.newer == nil) {
			what = "Looking at this computer…"
		}
		out = append(out, "   "+sGray.Render(what))
		if l.update && !m.checking {
			for _, p := range m.unknown {
				out = append(out, "   "+sWarn.Render(cut("Could not check "+p, w-4)))
			}
		}
		return out
	}
	if l.cursor-1 < l.top { // keep the group title in sight
		l.top = max(0, l.cursor-1)
	}
	if l.cursor >= l.top+h {
		l.top = l.cursor - h + 1
	}
	l.top = max(0, min(l.top, len(l.rows)-h))
	var left []string
	for i := l.top; i < min(len(l.rows), l.top+h); i++ {
		left = append(left, l.row(m, i, lw))
	}
	info := l.details(m)
	if side == 0 {
		out = append(out, left...)
		for i := len(left); i < h; i++ {
			out = append(out, "")
		}
		out = append(out, sRule.Render(strings.Repeat("─", w)))
		var lines []string
		for _, s := range info {
			lines = append(lines, wrap(s, w-4)...)
		}
		for i := 0; i < 4 && i < len(lines); i++ {
			out = append(out, "  "+lines[i])
		}
		return out
	}
	var right []string
	for _, s := range info {
		if s == "" {
			right = append(right, "")
		}
		right = append(right, wrap(s, side-3)...)
	}
	for i := 0; i < h; i++ {
		a, b := "", ""
		if i < len(left) {
			a = left[i]
		}
		if i < len(right) {
			b = right[i]
		}
		out = append(out, fit(a, lw)+" "+sRule.Render("│")+" "+b)
	}
	return out
}

func (l *list) row(m *Model, i, w int) string {
	r := l.rows[i]
	if r.item == nil {
		n, on := 0, 0
		for _, x := range l.rows[i+1:] {
			if x.item == nil {
				break
			}
			if l.can(m, x.item) {
				n++
				if l.selected[x.item.ID] {
					on++
				}
			}
		}
		return "  " + sTitle.Render(r.group) + "  " + sDim.Render(fmt.Sprintf("%d of %d", on, n))
	}
	it := r.item
	box, name := sDim.Render("[ ]"), sText
	switch {
	case !l.remove && !l.update && m.has(it.ID):
		box, name = sGreen.Render(" ● "), sGray
	case l.remove && !l.can(m, it):
		box, name = sDim.Render(" · "), sGray
	case l.selected[it.ID] && l.remove:
		box = sErr.Render("[✗]")
	case l.selected[it.ID]:
		box = sGreen.Render("[✓]")
	}
	right := archTag(it.Arch)
	switch v := m.inv[it.ID]; {
	case !m.has(it.ID):
	case l.update:
		right = sGray.Render(cut(versions(v, m.newer[it.ID]), max(12, w/3))) + "  " + right
	case l.remove:
		right = sGray.Render(cut(v, 18)) + "  " + right
	default:
		right = sGray.Render(strings.TrimSpace("installed "+cut(v, 14))) + "  " + right
	}
	mark := "  "
	if i == l.cursor {
		mark = sKey.Render("▌ ")
	}
	nw := w - 2 - 4 - 1 - ansi.StringWidth(right)
	s := box + " " + name.Render(fit(it.Name, nw)) + " " + right
	return mark + s
}

func (l *list) details(m *Model) []string {
	it := l.current()
	if it == nil {
		return nil
	}
	where := "Windows"
	if it.Target == "wsl" {
		where = "Ubuntu in WSL 2"
	}
	out := []string{sBold.Render(it.Name), fg(archColor(it.Arch)).Render(it.Arch.Label()) + sGray.Render(" on "+where)}
	if it.Vendor != "" {
		out = append(out, sGray.Render("By "+it.Vendor))
	}
	if m.has(it.ID) {
		out = append(out, sGreen.Render(strings.TrimSpace("Installed "+m.inv[it.ID])))
	}
	if l.update {
		out = append(out, sInfo.Render("Newest "+m.newer[it.ID]))
	}
	out = append(out, "")
	if l.remove && it.Keep != "" {
		out = append(out, sWarn.Render("Not removed by this app. ")+sText.Render(it.Keep+"."), "")
	}
	if it.Note != "" {
		out = append(out, sText.Render(it.Note), "")
	}
	if len(it.Covers) > 0 {
		out = append(out, sGray.Render("Takes the place of ")+sText.Render(strings.Join(it.Covers, ", ")), "")
	}
	if !l.remove && !l.update && len(it.Needs) > 0 {
		var n []string
		for _, id := range it.Needs {
			if !m.has(id) {
				n = append(n, m.cat.Get(id).Name)
			}
		}
		if len(n) > 0 {
			out = append(out, sGray.Render("Also installs ")+sText.Render(strings.Join(n, ", ")), "")
		}
	}
	if it.Manual() && !l.remove {
		_, hint := it.Page()
		out = append(out, sInfo.Render("You finish this one by hand. ")+sText.Render(hint), "")
	}
	return out
}
