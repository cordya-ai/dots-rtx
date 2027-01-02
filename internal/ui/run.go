package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/engine"
)

func (m *Model) runKey(k string) (tea.Model, tea.Cmd) {
	if k == "v" && m.dialog == noDialog {
		m.nextLevel()
		return m, nil
	}
	s := m.snap
	if s.Finished {
		todo := m.todo()
		switch k {
		case "up", "k":
			m.result = max(0, m.result-1)
		case "down", "j":
			m.result = min(max(0, len(todo)-1), m.result+1)
		case "o":
			if m.result < len(todo) {
				if url, _ := todo[m.result].item.Page(); url == "" {
					m.note = "There is no page for this one."
				} else if engine.Open(url) != nil {
					m.note = "Could not open " + url
				}
			}
		case "r":
			if m.unfinished() > 0 && !m.scanning {
				m.eng.Retry()
				m.snap.Finished = false
			}
		case "l":
			if p := m.eng.LogPath(); p != "" && engine.Open(p) != nil {
				m.note = "Could not open " + p
			}
		case "enter", "esc":
			m.screen, m.eng, m.menu = home, nil, 0
			clear(m.drop.selected)
			m.buildLists()
		case "q", "ctrl+c":
			return m, tea.Quit
		}
		return m, nil
	}
	if s.AskContinue && m.dialog == noDialog {
		switch k {
		case "y", "enter":
			m.eng.Continue()
			return m, nil
		}
	}
	switch m.dialog {
	case cancelDialog:
		switch k {
		case "y", "enter":
			m.eng.Cancel(false)
			m.dialog = noDialog
		case "n", "esc":
			m.dialog, m.quitNow = noDialog, false
		}
		return m, nil
	case forceDialog:
		switch k {
		case "y":
			m.eng.Cancel(true)
			m.dialog = noDialog
		case "n", "esc", "enter":
			m.dialog = noDialog
		}
		return m, nil
	}
	switch k {
	case "p", " ":
		if s.Canceling {
			break
		}
		if s.Paused {
			m.eng.Resume()
		} else {
			m.eng.Pause()
		}
	case "c", "esc", "q", "ctrl+c":
		m.quitNow = k == "q" || k == "ctrl+c"
		m.dialog = cancelDialog
		if s.Canceling {
			m.dialog = forceDialog
		}
	}
	return m, nil
}

func (m *Model) unfinished() int {
	n := 0
	for _, it := range m.snap.Items {
		if !it.Status.OK() {
			n++
		}
	}
	return n
}

func (m *Model) runTitle() string {
	s := m.snap
	what := "Installing"
	if s.Remove {
		what = "Uninstalling"
	} else if s.Update {
		what = "Updating"
	}
	switch {
	case s.Finished:
		return "Finished in " + clock(s.Ended.Sub(s.Started))
	case s.Canceling:
		return "Canceling"
	case s.Holding:
		return "Paused"
	case s.Paused:
		return "Pausing after this step"
	}
	return what + "   " + clock(time.Since(s.Started))
}

func (m *Model) runKeys() []key {
	s := m.snap
	level := key{"v", "log level: " + m.level.String()}
	switch {
	case s.Finished:
		k := []key{{"Enter", "home"}}
		if len(m.todo()) > 0 {
			k = append(k, key{"↑↓", "move"}, key{"o", "open its page"})
		}
		if m.unfinished() > 0 {
			k = append(k, key{"r", "try the rest again"})
		}
		return append(k, key{"l", "open the log"}, key{"q", "quit"})
	case m.dialog != noDialog:
		return []key{{"y", "yes"}, {"n", "no"}}
	case s.AskContinue:
		return []key{{"y", "go on with the emulated ones"}, {"c", "stop here"}}
	case s.Canceling:
		return []key{{"c", "force it to stop"}, level}
	case s.Paused:
		return []key{{"p", "resume"}, {"c", "cancel"}, level}
	}
	return []key{{"p", "pause"}, {"c", "cancel"}, level}
}

func finishedStatus(s engine.Status) bool { return s != engine.Pending && s != engine.Running }

// share is how much of the current item is done. Installers rarely say, so
// the download counts for the first two thirds.
func share(it engine.ItemState) float64 {
	f := max(0, it.Frac)
	switch it.Phase {
	case engine.Downloading:
		return f * 0.66
	case engine.Installing:
		return 0.66 + f*0.3
	}
	return 0
}

func (m *Model) runView(h int) []string {
	s := m.snap
	if s.Finished {
		return m.resultView(h)
	}
	done, part := 0, 0.0
	for _, it := range s.Items {
		if finishedStatus(it.Status) {
			done++
		}
	}
	if s.Current >= 0 {
		part = share(s.Items[s.Current])
	}
	bw := m.w - 6
	total := float64(done)
	if s.Current >= 0 && !finishedStatus(s.Items[s.Current].Status) {
		total += part
	}
	frac := total / float64(max(1, len(s.Items)))
	head := fmt.Sprintf("%d of %d", done, len(s.Items))
	pct := fmt.Sprintf("%3.0f%%", frac*100)
	c := green
	if s.Paused {
		c = amber
	}
	out := []string{"",
		"  " + sBold.Render(fit("Overall  "+head, bw-5)) + sTitle.Render(pct) + " ",
		"  " + bar(bw+1, frac, m.tick, c), ""}

	if s.Current >= 0 {
		it := s.Items[s.Current]
		phase, detail := string(it.Phase), ""
		if s.Remove && it.Phase == engine.Installing {
			phase = "Removing"
		} else if s.Update && it.Phase == engine.Installing {
			phase = "Updating"
		}
		if phase == "" {
			phase = "Preparing"
		}
		if it.Total > 0 {
			detail = size(it.Cur) + " of " + size(it.Total)
			if it.Speed > 0 && !s.Holding {
				detail += fmt.Sprintf("   %s/s", size(int64(it.Speed)))
			}
		} else if it.Frac >= 0 {
			detail = fmt.Sprintf("%.0f%%", it.Frac*100)
		}
		if s.Holding {
			phase = "Paused"
		}
		out = append(out,
			"  "+sTitle.Render("▶ ")+sBold.Render(it.Item.Name)+"  "+strings.TrimSpace(archTag(it.Item.Arch)),
			"  "+bar(bw+1, it.Frac, m.tick, c),
			"  "+sGray.Render(phase)+"   "+sText.Render(detail), "")
	} else {
		out = append(out, "  "+sGray.Render("Getting ready"), "", "", "")
	}

	if box := m.box(); box != nil {
		return append(out, box...)
	}

	rest := h - len(out)
	logs := min(8, rest/3)
	rows := rest - logs - 1
	first := 0
	for i, it := range s.Items {
		if !finishedStatus(it.Status) {
			first = max(0, i-rows/3)
			break
		}
	}
	first = max(0, min(first, len(s.Items)-rows))
	for i := first; i < first+rows; i++ {
		if i >= len(s.Items) {
			out = append(out, "")
			continue
		}
		it := s.Items[i]
		icon, text, st := statusText(it.Status, s)
		name := sText
		if it.Status == engine.Pending {
			name = sGray
		}
		if it.Detail != "" {
			text += ": " + it.Detail
		}
		nw := min(38, m.w/2)
		out = append(out, "  "+st.Render(icon)+" "+name.Render(fit(it.Item.Name, nw))+" "+archTag(it.Item.Arch)+"  "+st.Render(cut(text, m.w-nw-16)))
	}
	out = append(out, sRule.Render(strings.Repeat("─", m.w)))
	if len(s.Log) == 0 && logs > 0 && m.level != engine.LogFull {
		out = append(out, "  "+sDim.Render("Nothing to report at log level "+m.level.String()))
	}
	for _, l := range s.Log[max(0, len(s.Log)-logs):] {
		out = append(out, "  "+sDim.Render(cut(strings.ReplaceAll(l, "\t", " "), m.w-4)))
	}
	return out
}

func (m *Model) box() []string {
	var title, text string
	switch {
	case m.dialog == cancelDialog:
		title = "Cancel the rest?"
		text = "A download stops at once. An installer that is already changing Windows finishes first. What is installed stays, and you can resume later. (y/n)"
	case m.dialog == forceDialog:
		title = "Force the current installer to stop?"
		text = "Stopping an installer halfway can leave that application broken until you install it again. (y/n)"
	case m.snap.AskContinue:
		title = "Windows needs a restart before the last native applications can finish"
		text = "To keep native ARM64 first, stop here with c, restart Windows, open Dots RTX and choose Resume. Or press y to go on with the emulated ones now and the rest later."
	default:
		return nil
	}
	w := min(m.w-6, 90)
	out := []string{"  " + sWarn.Render("┌"+strings.Repeat("─", w-2)+"┐")}
	add := func(s string) { out = append(out, "  "+sWarn.Render("│ ")+fit(s, w-4)+sWarn.Render(" │")) }
	for _, l := range wrap(title, w-4) {
		add(sBold.Render(l))
	}
	for _, l := range wrap(text, w-4) {
		add(sText.Render(l))
	}
	return append(out, "  "+sWarn.Render("└"+strings.Repeat("─", w-2)+"┘"))
}

type todo struct {
	item   *catalog.Item
	status engine.Status
	detail string
}

// todo lists what is left for the user: everything that did not work, what
// says it is gone but is still there, and the pages to open.
func (m *Model) todo() []todo {
	var out []todo
	for _, it := range m.snap.Items {
		switch {
		case !it.Status.OK():
			out = append(out, todo{it.Item, it.Status, it.Detail})
		case m.snap.Remove && !m.scanning && m.has(it.Item.ID) && !it.WantsReboot:
			out = append(out, todo{it.Item, engine.NeedsYou, "Still found on this computer. Remove it from Windows Settings, under Installed apps"})
		}
	}
	for _, it := range m.snap.Manual {
		if !m.has(it.ID) {
			_, hint := it.Page()
			out = append(out, todo{it, engine.NeedsYou, hint})
		}
	}
	return out
}

func (m *Model) resultView(h int) []string {
	s := m.snap
	count := map[engine.Status]int{}
	reboot := false
	for _, it := range s.Items {
		count[it.Status]++
		reboot = reboot || it.WantsReboot || it.Status == engine.Restart
	}
	var parts []string
	for _, st := range []engine.Status{engine.Done, engine.Already, engine.NeedsYou, engine.Restart, engine.Failed, engine.Blocked, engine.Canceled} {
		if count[st] > 0 {
			icon, text, style := statusText(st, s)
			parts = append(parts, style.Render(icon+" "+fmt.Sprint(count[st])+" "+strings.ToLower(text)))
		}
	}
	good := count[engine.Done] + count[engine.Already]
	out := []string{"", "  " + bar(m.w-5, float64(good)/float64(max(1, len(s.Items))), m.tick, green), "",
		"  " + strings.Join(parts, sDim.Render("   "))}
	if reboot {
		out = append(out, "", "  "+sWarn.Render("Restart Windows to finish. Then open Dots RTX again; if something is left, choose Resume."))
	}
	list := m.todo()
	out = append(out, "")
	if len(list) == 0 {
		if s.Remove {
			return append(out, "  "+sText.Render("Everything you picked was removed."))
		}
		if s.Update {
			return append(out, "  "+sText.Render("Everything you picked is up to date."))
		}
		return append(out, "  "+sText.Render("Everything you picked is installed."))
	}
	out = append(out, "  "+sBold.Render("Left to do"))
	m.result = min(m.result, len(list)-1)
	info := wrap(list[m.result].detail, m.w-6)
	rows := h - len(out) - len(info) - 1
	top := max(0, min(m.result-rows/2, len(list)-rows))
	for i := top; i < min(len(list), top+rows); i++ {
		t := list[i]
		icon, text, st := statusText(t.status, s)
		mark := "  "
		if i == m.result {
			mark = sKey.Render("▌ ")
		}
		nw := min(38, m.w/2)
		out = append(out, "  "+mark+st.Render(icon)+" "+sText.Render(fit(t.item.Name, nw))+" "+st.Render(text))
	}
	out = append(out, "")
	for _, l := range info {
		out = append(out, "    "+sGray.Render(l))
	}
	return out
}
