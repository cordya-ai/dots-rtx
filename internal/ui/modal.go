package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// modal is a small window over the screen that waits for one button.
type modal struct {
	title   string
	msg     string
	detail  []string
	buttons []string
	at      int
	esc     int // the button Esc presses, or -1 when Esc does nothing
	act     func(m *Model, button int) tea.Cmd
}

// ParseErrorMessage is the question shown when apps.json cannot be used.
const ParseErrorMessage = "Error in parsing the configuration file. Do you want to edit it or quit?"

func (m *Model) modalKey(k string) (tea.Model, tea.Cmd) {
	d := m.modal
	press := func(i int) (tea.Model, tea.Cmd) {
		m.modal = nil
		return m, d.act(m, i)
	}
	switch k {
	case "ctrl+c":
		return m, tea.Quit
	case "left", "shift+tab", "h":
		d.at = (d.at + len(d.buttons) - 1) % len(d.buttons)
	case "right", "tab", "l":
		d.at = (d.at + 1) % len(d.buttons)
	case "enter", " ":
		return press(d.at)
	case "esc":
		if d.esc >= 0 {
			return press(d.esc)
		}
	default:
		for i, b := range d.buttons {
			if strings.EqualFold(k, b[:1]) {
				return press(i)
			}
		}
	}
	return m, nil
}

// overlay draws the modal in the middle of the body lines.
func (d *modal) overlay(body []string, w, h int) []string {
	bw := min(w-6, 82)
	inner := bw - 6
	var c []string
	c = append(c, sWarn.Bold(true).Render(d.title), "")
	for _, l := range wrap(d.msg, inner) {
		c = append(c, sBold.Render(l))
	}
	if len(d.detail) > 0 {
		c = append(c, "")
		for _, x := range d.detail {
			for _, l := range wrap(x, inner) {
				c = append(c, sGray.Render(l))
			}
		}
	}
	var bs []string
	for i, b := range d.buttons {
		if i == d.at {
			bs = append(bs, sPill.Render(b))
		} else {
			bs = append(bs, lipgloss.NewStyle().Foreground(white).Background(line).Padding(0, 1).Render(b))
		}
	}
	c = append(c, "", strings.Join(bs, "  "))
	if room := h - 2; len(c) > room && room > 4 { // keep the buttons when the window is short
		c = append(c[:room-2], "…", c[len(c)-1])
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(amber).
		Padding(0, 2).Width(bw - 2).Render(strings.Join(c, "\n"))
	lines := strings.Split(box, "\n")
	out := make([]string, max(h, len(body)))
	copy(out, body)
	top := max(0, (h-len(lines))/2)
	left := strings.Repeat(" ", max(0, (w-ansi.StringWidth(lines[0]))/2))
	for i, l := range lines {
		if top+i < len(out) {
			out[top+i] = left + l
		}
	}
	return out
}
