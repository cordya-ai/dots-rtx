// Package ui is the terminal interface.
package ui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/engine"
	"github.com/evandroreis-cordya/dots-rtx/internal/plan"
)

type screen int

const (
	home screen = iota
	install
	installed
	updates
	review
	running
	editing
)

type Model struct {
	version   string
	cat       *catalog.Catalog
	backend   engine.Backend
	dir       string
	simulated bool
	level     engine.Level

	w, h     int
	tick     int
	screen   screen
	menu     int
	scanning bool
	scanned  bool
	inv      map[string]string
	problems []string
	pick     list              // applications to install
	drop     list              // applications to uninstall
	fresh    list              // applications to update
	newer    map[string]string // the newer versions, nil until they were looked up
	checking bool
	unknown  []string // where newer versions could not be looked up
	note     string

	plan    *plan.Plan
	planErr error
	scroll  int
	from    screen

	eng     *engine.Engine
	snap    engine.Snapshot
	dialog  dialog
	result  int
	rescan  bool // the list of installed apps is older than the last run
	quitNow bool

	cfgPath  string            // apps.json, the list of applications
	cfgErr   error             // apps.json is not readable JSON
	cfgProbs []catalog.Problem // what is wrong in apps.json
	modal    *modal
	ed       *editor
	prog     *scanProgress
}

// scanProgress is written by the scan and read on every tick.
type scanProgress struct {
	mu          sync.Mutex
	done, total int
	left        []string
}

func (p *scanProgress) set(done, total int, left []string) {
	p.mu.Lock()
	p.done, p.total, p.left = done, total, left
	p.mu.Unlock()
}

func (p *scanProgress) get() (int, int, []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.done, p.total, p.left
}

type dialog int

const (
	noDialog dialog = iota
	cancelDialog
	forceDialog
)

type (
	tickMsg time.Time
	scanMsg struct {
		inv      map[string]string
		problems []string
	}
	newerMsg scanMsg
)

func New(version string, c *catalog.Catalog, b engine.Backend, dir string, simulated bool, level engine.Level) *Model {
	m := &Model{version: version, backend: b, dir: dir, simulated: simulated, level: level, inv: map[string]string{}, w: 100, h: 30,
		cfgPath: filepath.Join(dir, catalog.FileName), prog: &scanProgress{}}
	m.pick.selected, m.drop.selected, m.fresh.selected = map[string]bool{}, map[string]bool{}, map[string]bool{}
	m.drop.remove, m.fresh.update = true, true
	if c == nil {
		c = &catalog.Catalog{}
	}
	m.useCatalog(c)
	return m
}

// UseFile tells the interface where the list came from and what is wrong
// with it. If it cannot be used, the interface asks to edit it or quit.
func (m *Model) UseFile(path string, problems []catalog.Problem, err error) {
	m.cfgPath, m.cfgProbs, m.cfgErr = path, problems, err
	if m.ready() {
		m.offerNewerList()
		return
	}
	d := &modal{title: "Configuration file", msg: ParseErrorMessage, buttons: []string{"Edit", "Quit"}, esc: -1,
		act: func(m *Model, b int) tea.Cmd {
			if b == 1 {
				return tea.Quit
			}
			m.openEditor()
			return nil
		}}
	d.detail = []string{path}
	if err != nil {
		d.detail = append(d.detail, err.Error())
	}
	for i, p := range problems {
		if i == 3 {
			d.detail = append(d.detail, fmt.Sprintf("and %d more", len(problems)-3))
			break
		}
		d.detail = append(d.detail, p.String())
	}
	m.modal = d
}

// ready reports whether the list of applications can be used.
func (m *Model) ready() bool { return m.cfgErr == nil && len(m.cfgProbs) == 0 }

// useCatalog switches to a list of applications, keeping what was picked.
func (m *Model) useCatalog(c *catalog.Catalog) {
	m.cat, m.cfgErr, m.cfgProbs = c, nil, nil
	for _, it := range c.Items {
		if _, ok := m.pick.selected[it.ID]; !ok {
			m.pick.selected[it.ID] = it.Default
		}
	}
	m.buildLists()
}

func (m *Model) buildLists() {
	m.pick.build(m)
	m.drop.build(m)
	m.fresh.build(m)
}

func (m *Model) has(id string) bool { _, ok := m.inv[id]; return ok }

func (m *Model) installedSet() map[string]bool {
	s := map[string]bool{}
	for id := range m.inv {
		s[id] = true
	}
	return s
}

func (m *Model) scan() tea.Cmd {
	if m.scanning || m.checking || !m.ready() {
		return nil
	}
	m.scanning = true
	c, p := m.cat, &scanProgress{}
	m.prog = p
	return func() tea.Msg {
		inv, problems := m.backend.Scan(c, p.set)
		return scanMsg{inv, problems}
	}
}

// check looks for newer versions of what is installed, once per scan.
func (m *Model) check() tea.Cmd {
	if m.scanning || m.checking || m.newer != nil || !m.ready() {
		return nil
	}
	m.checking = true
	c, inv, p := m.cat, m.inv, &scanProgress{}
	m.prog = p
	return func() tea.Msg {
		newer, problems := m.backend.Updates(c, inv, p.set)
		return newerMsg{newer, problems}
	}
}

func tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) Init() tea.Cmd {
	var scan tea.Cmd
	if m.modal == nil { // a question about the list comes first
		scan = m.scan()
	}
	return tea.Batch(tea.SetWindowTitle("Dots RTX "+m.version), scan, tick())
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		m.tick++
		var cmd tea.Cmd
		if m.eng != nil && m.screen == running {
			was := m.snap.Finished
			m.snap = m.eng.Snapshot()
			if m.snap.Finished && !was {
				m.dialog, m.result = noDialog, 0
				for _, it := range m.snap.Items {
					if it.Status.OK() {
						delete(m.newer, it.Item.ID)
					}
				}
				cmd = m.scan()
				if m.quitNow {
					return m, tea.Quit
				}
			}
		}
		return m, tea.Batch(cmd, tick())
	case scanMsg:
		m.scanning, m.scanned = false, true
		m.inv, m.problems = msg.inv, msg.problems
		if m.inv == nil {
			m.inv = map[string]string{}
		}
		m.buildLists()
		if m.screen == updates {
			return m, m.check()
		}
	case newerMsg:
		m.checking = false
		m.newer, m.unknown = msg.inv, msg.problems
		if m.newer == nil {
			m.newer = map[string]string{}
		}
		clear(m.fresh.selected)
		for id := range m.newer {
			m.fresh.selected[id] = true
		}
		m.fresh.build(m)
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m *Model) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	m.note = ""
	if m.modal != nil {
		return m.modalKey(k)
	}
	if m.screen == editing {
		return m.edKey(msg)
	}
	if m.screen == running {
		return m.runKey(k)
	}
	if k == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.screen {
	case home:
		return m.homeKey(k)
	case install, installed, updates:
		l := m.listOf(m.screen)
		if l.key(m, k, msg.Runes) {
			return m, nil
		}
		switch k {
		case "tab":
			if m.screen != updates {
				m.screen = install + installed - m.screen
			}
		case "esc":
			m.screen = home
		case "q":
			return m, tea.Quit
		case "enter":
			if m.screen == updates && m.newer != nil && len(m.newer) == 0 {
				m.note = "There is nothing to update."
			} else if l.count(m) == 0 && !m.scanning && !m.checking {
				m.note = "Select at least one application with Space."
			} else if m.scanning || m.checking {
				m.note = stillLooking
			} else {
				m.openReview()
			}
		}
	case review:
		switch k {
		case "esc", "backspace":
			m.screen = m.from
		case "up", "k":
			m.scroll--
		case "down", "j":
			m.scroll++
		case "pgup":
			m.scroll -= 10
		case "pgdown", " ":
			m.scroll += 10
		case "A":
			if m.needsAdmin() > 0 {
				st := engine.NewStoreFor(m.dir, m.plan, m.selectedIDs())
				if err := st.Save(); err != nil {
					m.note = err.Error()
				} else if err := engine.RelaunchElevated(); err != nil {
					m.note = "Windows did not open it as administrator."
				} else {
					return m, tea.Quit
				}
			}
		case "enter":
			if m.planErr == nil && len(m.plan.Entries)+len(m.plan.Manual) > 0 {
				st := engine.NewStoreFor(m.dir, m.plan, m.selectedIDs())
				if err := st.Save(); err != nil {
					m.note = "Could not save the run: " + err.Error()
					return m, nil
				}
				m.start(st)
			}
		case "q":
			return m, tea.Quit
		}
	}
	return m, nil
}

const stillLooking = "Still looking at this computer. Try again in a moment."

func (m *Model) listOf(s screen) *list {
	switch s {
	case installed:
		return &m.drop
	case updates:
		return &m.fresh
	}
	return &m.pick
}

func (m *Model) selection() map[string]bool {
	l := m.listOf(m.from)
	s := map[string]bool{}
	for id, on := range l.selected {
		if it := m.cat.Get(id); on && it != nil && l.can(m, it) {
			s[id] = true
		}
	}
	return s
}

func (m *Model) selectedIDs() []string {
	s := m.selection()
	var out []string
	for _, it := range m.cat.Items {
		if s[it.ID] {
			out = append(out, it.ID)
		}
	}
	return out
}

func (m *Model) openReview() {
	m.from, m.screen, m.scroll = m.screen, review, 0
	switch m.from {
	case installed:
		m.plan, m.planErr = plan.BuildRemoval(m.cat, m.selection()), nil
	case updates:
		m.plan, m.planErr = plan.BuildUpdate(m.cat, m.selection()), nil
	default:
		m.plan, m.planErr = plan.Build(m.cat, m.selection(), m.installedSet())
	}
}

func (m *Model) start(st *engine.Store) {
	m.eng = engine.New(m.plan, m.backend, st)
	m.eng.SetLogLevel(m.level)
	m.eng.Start()
	m.snap = m.eng.Snapshot()
	m.snap.Finished = false
	m.screen, m.dialog = running, noDialog
}

func (m *Model) resume() {
	st := engine.OpenStore(m.dir)
	if st == nil {
		return
	}
	sel := map[string]bool{}
	for _, id := range st.Selected() {
		sel[id] = true
	}
	m.from = install
	switch {
	case st.Remove():
		m.from = installed
		m.plan, m.planErr = plan.BuildRemoval(m.cat, sel), nil
	case st.Update():
		m.from = updates
		m.plan, m.planErr = plan.BuildUpdate(m.cat, sel), nil
	default:
		m.plan, m.planErr = plan.Build(m.cat, sel, m.installedSet())
	}
	if m.planErr != nil {
		m.note = m.planErr.Error()
		return
	}
	m.start(st)
}

func (m *Model) needsAdmin() int {
	n := 0
	if m.plan != nil && !m.plan.Remove && !m.backend.Elevated() {
		for _, e := range m.plan.Entries {
			if e.Item.Admin == "required" {
				n++
			}
		}
	}
	return n
}

// --- home

type choice struct{ id, title, hint string }

var levelHint = map[engine.Level]string{
	engine.LogFull:    "Logs all output. Enter changes it",
	engine.LogWarning: "Logs warnings and errors. Enter changes it",
	engine.LogErrors:  "Logs errors only. Enter changes it",
}

// nextLevel switches the log level and remembers it for the next start.
func (m *Model) nextLevel() {
	m.level = m.level.Next()
	if m.eng != nil {
		m.eng.SetLogLevel(m.level)
		fin := m.snap.Finished
		m.snap = m.eng.Snapshot()
		m.snap.Finished = fin
	}
	if err := engine.SaveLevel(m.dir, m.level); err != nil {
		m.note = "Could not save the log level: " + err.Error()
	}
}

func (m *Model) choices() []choice {
	var c []choice
	if st := engine.OpenStore(m.dir); st != nil && st.Left() > 0 {
		what := "install"
		if st.Remove() {
			what = "removal"
		} else if st.Update() {
			what = "update"
		}
		c = append(c, choice{"resume", "Resume the last " + what, fmt.Sprintf("%d left, from %s", st.Left(), st.Created().Format("2 Jan 15:04"))})
	}
	hint := fmt.Sprintf("%d in the catalog, native ARM64 first", len(m.cat.Items))
	c = append(c, choice{"install", "Install applications", hint})
	hint = "Looking at this computer…"
	if m.scanned && !m.scanning {
		hint = fmt.Sprintf("%d found. See them and uninstall the ones you pick", len(m.inv))
	}
	c = append(c, choice{"installed", "Installed applications", hint})
	hint = "Find newer versions of what you have"
	switch {
	case m.checking:
		hint = "Looking for newer versions…"
	case len(m.newer) > 0:
		hint = plural(len(m.newer), "newer version", "newer versions") + " found. Pick what to update"
	case m.newer != nil:
		hint = "No newer versions found"
	}
	c = append(c, choice{"updates", "Update applications", hint})
	if !m.backend.Elevated() {
		c = append(c, choice{"admin", "Reopen as administrator", "Many installers need it, and Windows then asks only once"})
	}
	c = append(c, choice{"log", "Log level: " + m.level.String(), levelHint[m.level]})
	c = append(c, choice{"apps", "Edit the application list", "Add, change or remove applications, saved in " + filepath.Base(m.cfgPath)})
	return append(c, choice{"scan", "Look again", "Check what is installed right now, and its updates"}, choice{"quit", "Quit", ""})
}

func (m *Model) homeKey(k string) (tea.Model, tea.Cmd) {
	c := m.choices()
	m.menu = min(m.menu, len(c)-1)
	switch k {
	case "up", "k":
		m.menu = (m.menu + len(c) - 1) % len(c)
	case "down", "j", "tab":
		m.menu = (m.menu + 1) % len(c)
	case "q", "esc":
		return m, tea.Quit
	case "enter", " ":
		switch c[m.menu].id {
		case "resume":
			if m.scanning || m.checking {
				m.note = stillLooking
			} else {
				m.resume()
			}
		case "apps":
			m.openEditor()
		case "install":
			m.screen = install
		case "installed":
			m.screen = installed
		case "updates":
			m.screen = updates
			return m, m.check()
		case "admin":
			if err := engine.RelaunchElevated(); err != nil {
				m.note = "Windows did not open it as administrator."
			} else {
				return m, tea.Quit
			}
		case "log":
			m.nextLevel()
		case "scan":
			if !m.checking {
				m.newer = nil
			}
			return m, m.scan()
		case "quit":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *Model) facts() [][2]string {
	yes := func(id, ok, no string) string {
		if m.has(id) {
			return sGreen.Render("● ") + sText.Render(strings.TrimSpace(ok+" "+m.inv[id]))
		}
		if !m.scanned {
			return sDim.Render("○ checking")
		}
		return sWarn.Render("○ ") + sText.Render(no)
	}
	cpu := sGreen.Render("● ") + sText.Render("ARM64")
	if runtime.GOARCH != "arm64" {
		cpu = sWarn.Render("○ ") + sText.Render(runtime.GOARCH+", not the ARM64 build")
	}
	admin := sGreen.Render("● ") + sText.Render("Yes")
	if !m.backend.Elevated() {
		admin = sWarn.Render("○ ") + sText.Render("No")
	}
	free := engine.FreeSpace()
	disk := sGreen.Render("● ")
	if free < 100<<30 {
		disk = sWarn.Render("○ ")
	}
	f := [][2]string{{"Processor", cpu}, {"Administrator", admin}, {"NVIDIA driver", yes("nvidia-driver", "", "Not found")},
		{"Ubuntu (WSL 2)", yes("wsl", "Ready", "Not installed yet")}, {"Free space", disk + sText.Render(size(int64(free)))}}
	if m.simulated {
		return [][2]string{{"Mode", sWarn.Render("○ ") + sText.Render("Simulation. Nothing on this computer changes")}}
	}
	return f
}

func (m *Model) homeView(h int) []string {
	out := []string{""}
	facts := m.facts()
	if h < 20 && len(facts) > 1 { // small window: two facts per line
		for i := 0; i < len(facts); i += 2 {
			s := "  " + sGray.Render(fit(facts[i][0], 15)) + fit(facts[i][1], 24)
			if i+1 < len(facts) {
				s += sGray.Render(fit(facts[i+1][0], 15)) + facts[i+1][1]
			}
			out = append(out, s)
		}
	} else {
		for _, f := range facts {
			out = append(out, "  "+sGray.Render(fit(f[0], 17))+f[1])
		}
	}
	for i, p := range append(m.problems[:len(m.problems):len(m.problems)], m.unknown...) {
		if i == 2 {
			break
		}
		out = append(out, "  "+sWarn.Render("Could not check "+p))
	}
	out = append(out, "")
	for i, c := range m.choices() {
		if i == min(m.menu, len(m.choices())-1) {
			out = append(out, "  "+sKey.Render("▌ ")+sBold.Render(fit(c.title, 27))+sText.Render(c.hint))
		} else {
			out = append(out, "    "+sText.Render(fit(c.title, 27))+sDim.Render(c.hint))
		}
	}
	return out
}

// --- review

func (m *Model) reviewLines() []string {
	var out []string
	add := func(s string) { out = append(out, s) }
	block := func(style func(...string) string, s string) {
		for _, l := range wrap(s, m.w-6) {
			add("  " + style(l))
		}
	}
	if m.planErr != nil {
		block(sErr.Render, m.planErr.Error())
		return out
	}
	p := m.plan
	if p.Remove {
		add("  " + sBold.Render(plural(len(p.Entries), "application", "applications")+" will be uninstalled"))
		add("")
		if d := plan.Dependents(m.cat, m.selection(), m.installedSet()); len(d) > 0 {
			var n []string
			for _, it := range d {
				n = append(n, it.Name)
			}
			block(sWarn.Render, "These stay, but may stop working because they depend on what you remove: "+strings.Join(n, ", ")+".")
			add("")
		}
		for i, e := range p.Entries {
			add(fmt.Sprintf("  %s %s", sDim.Render(fmt.Sprintf("%3d", i+1)), sText.Render(e.Item.Name)))
			for _, s := range e.Item.Remove {
				if s.Type == "delete" {
					add("      " + sErr.Render("Deletes "+strings.Join(s.Paths, ", ")+" and everything in it"))
				}
			}
		}
		return out
	}
	if p.Update {
		add("  " + sBold.Render(plural(len(p.Entries), "application", "applications")+" will be updated"))
		block(sGray.Render, "Close these applications first. An installer can fail, or close them for you, while they are open.")
	}
	added := 0
	for _, e := range p.Entries {
		if e.Added {
			added++
		}
	}
	s := plural(len(p.Entries), "application", "applications") + " will be installed"
	if added > 0 {
		s += fmt.Sprintf(", %d of them because others need them", added)
	}
	if !p.Update {
		add("  " + sBold.Render(s))
	}
	if n := m.needsAdmin(); n > 0 {
		block(sWarn.Render, plural(n, "application needs", "applications need")+" administrator rights and will not run in this window. Press A to reopen as administrator and keep your selection.")
	}
	n := 0
	for _, phase := range plan.Phases {
		first := true
		for _, e := range p.Entries {
			if e.Item.Arch != phase {
				continue
			}
			if first {
				first = false
				k := 0
				for _, x := range p.Entries {
					if x.Item.Arch == phase {
						k++
					}
				}
				title := map[catalog.Arch]string{catalog.Native: "First: native ARM64", catalog.Emulated: "Then: emulated", catalog.Unverified: "Last: not verified on ARM64"}[phase]
				add("")
				add("  " + fg(archColor(phase)).Bold(true).Render(title) + sDim.Render(fmt.Sprintf("  %d", k)))
			}
			n++
			l := fmt.Sprintf("  %s %s", sDim.Render(fmt.Sprintf("%3d", n)), sText.Render(e.Item.Name))
			if e.Item.Target == "wsl" {
				l += sDim.Render("  Ubuntu")
			}
			if p.Update && m.newer[e.Item.ID] != "" {
				l += "  " + sGray.Render(versions(m.inv[e.Item.ID], m.newer[e.Item.ID]))
			}
			if e.Added {
				l += sInfo.Render("  needed by your selection")
			}
			add(l)
		}
	}
	if len(p.Manual) > 0 {
		add("")
		add("  " + sInfo.Bold(true).Render("By hand, at the end") + sDim.Render(fmt.Sprintf("  %d", len(p.Manual))))
		for _, it := range p.Manual {
			_, hint := it.Page()
			add("      " + sText.Render(it.Name) + "  " + sDim.Render(hint))
		}
	}
	return out
}

// --- frame

func (m *Model) View() string {
	if m.w < 60 || m.h < 18 {
		return "\n  Dots RTX v" + m.version + "\n\n  Please make this window larger (at least 60 x 18)."
	}
	var keys []key
	sub := ""
	switch m.screen {
	case home:
		sub = "Your apps, native ARM64 first"
		keys = []key{{"↑↓", "move"}, {"Enter", "choose"}, {"q", "quit"}}
	case install:
		sub = fmt.Sprintf("Install   %d selected", m.pick.count(m))
		keys = []key{{"Space", "select"}, {"Enter", "review"}, {"a", "all shown"}, {"n", "none"}, {"d", "recommended"}, {"f", "filter"}, {"/", "search"}, {"←→", "group"}, {"Tab", "installed"}, {"Esc", "home"}}
	case installed:
		sub = fmt.Sprintf("Installed   %d found, %d selected to uninstall", len(m.inv), m.drop.count(m))
		keys = []key{{"Space", "select"}, {"Enter", "review"}, {"a", "all shown"}, {"n", "none"}, {"f", "filter"}, {"/", "search"}, {"←→", "group"}, {"Tab", "install"}, {"Esc", "home"}}
	case updates:
		sub = fmt.Sprintf("Update   %d found, %d selected", len(m.newer), m.fresh.count(m))
		keys = []key{{"Space", "select"}, {"Enter", "review"}, {"a", "all shown"}, {"n", "none"}, {"f", "filter"}, {"/", "search"}, {"←→", "group"}, {"Esc", "home"}}
	case review:
		sub = "Review before installing"
		do := "start installing"
		if m.plan.Remove {
			sub, do = "Review before uninstalling", "uninstall them"
		} else if m.plan.Update {
			sub, do = "Review before updating", "start updating"
		}
		keys = []key{{"Enter", do}, {"↑↓", "scroll"}, {"Esc", "change"}}
		if m.needsAdmin() > 0 {
			keys = append(keys, key{"A", "reopen as administrator"})
		}
	case running:
		sub = m.runTitle()
		keys = m.runKeys()
	case editing:
		sub = m.edTitle()
		keys = m.edKeys()
	}
	if m.modal != nil {
		keys = []key{{"←→", "choose"}, {"Enter", "press"}}
	}
	if m.simulated {
		sub += "   (simulation)"
	}
	out := m.head(sub)
	h := m.h - len(out) - 2
	showScan := (m.scanning || m.checking) && (m.screen == home || m.screen == installed || m.screen == updates) && h > 8
	if showScan {
		out = append(out, m.scanLine(), "")
		h -= 2
	}
	var body []string
	switch m.screen {
	case home:
		if m.ready() {
			body = m.homeView(h)
		}
	case install:
		body = m.pick.view(m, m.w, h)
	case installed:
		body = m.drop.view(m, m.w, h)
	case updates:
		body = m.fresh.view(m, m.w, h)
	case review:
		lines := m.reviewLines()
		m.scroll = max(0, min(m.scroll, len(lines)-h))
		body = lines[m.scroll:]
	case running:
		body = m.runView(h)
	case editing:
		body = m.edView(h)
	}
	if m.modal != nil {
		body = m.modal.overlay(body, m.w, h)
	}
	for i := 0; i < h; i++ {
		s := ""
		if i < len(body) {
			s = cut(body[i], m.w)
		}
		out = append(out, s)
	}
	if m.note != "" {
		out = append(out, "  "+sWarn.Render(cut(m.note, m.w-4)))
	} else {
		out = append(out, sRule.Render(strings.Repeat("─", m.w)))
	}
	out = append(out, footer(m.w, keys...))
	return strings.Join(out, "\n")
}

// head is the banner and the rule under it.
func (m *Model) head(sub string) []string {
	out := append([]string{""}, banner(m.version, sub, m.w, m.h, m.screen == home)...)
	return append(out, sRule.Render(strings.Repeat("─", m.w)))
}

// bodyHeight is the room between the banner and the footer.
func (m *Model) bodyHeight() int { return m.h - len(m.head("")) - 2 }

// scanLine shows how far the look at the computer has got.
func (m *Model) scanLine() string {
	done, total, left := m.prog.get()
	frac := -1.0
	count := ""
	if total > 0 {
		frac = float64(done) / float64(total)
		count = fmt.Sprintf(" %d of %d", done, total)
	}
	what := "Looking at what is installed "
	if m.checking {
		what = "Looking for newer versions "
	}
	s := "  " + sTitle.Render(what) + bar(max(10, min(36, m.w/4)), frac, m.tick, green) + sGray.Render(count)
	if len(left) > 0 {
		s += sDim.Render("   " + strings.Join(left, ", "))
	}
	return cut(s, m.w)
}

// offerNewerList asks to update apps.json when this version brings a newer
// built-in list, so fixes to built-in applications reach people who already
// have the file.
func (m *Model) offerNewerList() {
	builtIn, err := catalog.Load()
	if err != nil || !catalog.Newer(m.cat, builtIn) {
		return
	}
	m.modal = &modal{title: "Newer list of applications",
		msg: "This version of Dots RTX comes with a newer list of applications than your " + filepath.Base(m.cfgPath) + ". Update it?",
		detail: []string{"Applications you added stay. Built-in applications you changed or removed come back as they are built in, with their fixes.",
			"Your current file is kept as " + filepath.Base(m.cfgPath) + ".bak."},
		buttons: []string{"Update", "Keep mine"}, esc: 1,
		act: func(m *Model, b int) tea.Cmd {
			c := m.cat
			if b == 0 {
				c = catalog.Merge(m.cat, builtIn)
				if p := c.Problems(); len(p) > 0 {
					m.note = "Could not update the list: " + p[0].String()
					return m.scan()
				}
			} else {
				c.Version = builtIn.Version // do not ask again for this list
			}
			if err := c.Save(m.cfgPath); err != nil {
				m.note = "Could not save " + m.cfgPath + ": " + err.Error()
			} else if b == 0 {
				m.note = "The list of applications was updated."
			}
			m.useCatalog(c)
			return m.scan()
		}}
}
