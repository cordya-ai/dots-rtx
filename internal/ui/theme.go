package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/engine"
)

const (
	green  = lipgloss.Color("#76B900")
	mint   = lipgloss.Color("#B9F04A")
	amber  = lipgloss.Color("#F2B134")
	red    = lipgloss.Color("#FF6B6B")
	blue   = lipgloss.Color("#6CB6FF")
	white  = lipgloss.Color("#F2F5EE")
	gray   = lipgloss.Color("#9AA39A")
	dim    = lipgloss.Color("#6B746B")
	line   = lipgloss.Color("#39423A")
	ground = lipgloss.Color("#10140F")
	picked = lipgloss.Color("#1F2B14")
)

func fg(c lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

var (
	sText   = fg(white)
	sGray   = fg(gray)
	sDim    = fg(dim)
	sGreen  = fg(green)
	sBold   = fg(white).Bold(true)
	sTitle  = fg(mint).Bold(true)
	sWarn   = fg(amber)
	sErr    = fg(red)
	sInfo   = fg(blue)
	sRule   = fg(line)
	sPill   = lipgloss.NewStyle().Foreground(ground).Background(green).Bold(true).Padding(0, 1)
	sKey    = fg(mint).Bold(true)
	sPicked = lipgloss.NewStyle().Background(picked)
)

// The logos are drawn in three sizes of one rounded font family, and the
// largest that fits is shown.
var hugeLogo = []string{
	`▄▄▄▄▄       ▄▄▄▄    ▄▄▄▄▄▄▄▄    ▄▄▄▄              ▄▄▄▄▄▄    ▄▄▄▄▄▄▄▄  ▄▄▄  ▄▄▄`,
	`██▀▀▀██    ██▀▀██   ▀▀▀██▀▀▀  ▄█▀▀▀▀█             ██▀▀▀▀██  ▀▀▀██▀▀▀   ██▄▄██ `,
	`██    ██  ██    ██     ██     ██▄                 ██    ██     ██       ████  `,
	`██    ██  ██    ██     ██      ▀████▄             ███████      ██        ██   `,
	`██    ██  ██    ██     ██          ▀██            ██  ▀██▄     ██       ████  `,
	`██▄▄▄██    ██▄▄██      ██     █▄▄▄▄▄█▀            ██    ██     ██      ██  ██ `,
	`▀▀▀▀▀       ▀▀▀▀       ▀▀      ▀▀▀▀▀              ▀▀    ▀▀▀    ▀▀     ▀▀▀  ▀▀▀`,
}

var bigLogo = []string{
	`▄▄▄▄    ▄▄▄▄ ▄▄▄▄▄▄▄  ▄▄▄▄         ▄▄▄▄▄ ▄▄▄▄▄▄▄ ▄    ▄`,
	`█   ▀▄ ▄▀  ▀▄   █    █▀   ▀        █   ▀█   █     █  █ `,
	`█    █ █    █   █    ▀█▄▄▄         █▄▄▄▄▀   █      ██  `,
	`█    █ █    █   █        ▀█        █   ▀▄   █     ▄▀▀▄ `,
	`█▄▄▄▀   █▄▄█    █    ▀▄▄▄█▀        █    ▀   █    ▄▀  ▀▄`,
}

var smallLogo = []string{
	`╺┳┓┏━┓╺┳╸┏━┓   ┏━┓╺┳╸╻ ╻`,
	` ┃┃┃ ┃ ┃ ┗━┓   ┣┳┛ ┃ ┏╋┛`,
	`╺┻┛┗━┛ ╹ ┗━┛   ╹┗╸ ╹ ╹ ╹`,
}

// Copyright is shown under the name on every screen, followed by Site.
const (
	Copyright = "Copyright (C) 2027, Cordya AI."
	Site      = "https://cordya.ai"
)

// gradient colors text from green to mint, left to right.
func gradient(s string, n int) string {
	from, to := [3]int{0x4F, 0x9A, 0x00}, [3]int{0xC8, 0xFF, 0x5A}
	var b strings.Builder
	i := 0
	for _, r := range s {
		if r == ' ' {
			b.WriteRune(r)
		} else {
			mix := func(k int) int { return from[k] + (to[k]-from[k])*i/max(1, n-1) }
			b.WriteString(fg(lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", mix(0), mix(1), mix(2)))).Render(string(r)))
		}
		i++
	}
	return b.String()
}

// banner picks the largest logo that leaves room for the screen below it.
// A blank line keeps the copyright apart from the logo and the name.
func banner(version, right string, w, h int, home bool) []string {
	title := sBold.Render("Dots RTX") + " " + sPill.Render("v"+version)
	legal := cut("  "+sGray.Render(Copyright)+"  "+sInfo.Render(Site), w)
	logo := hugeLogo
	if w < ansi.StringWidth(hugeLogo[0])+4 || h < 32 {
		logo = bigLogo
		if !home || w < ansi.StringWidth(bigLogo[0])+4 || h < 26 {
			n := ansi.StringWidth(smallLogo[0])
			return []string{
				cut("  "+gradient(smallLogo[0], n)+"   "+title, w),
				cut("  "+gradient(smallLogo[1], n)+"   "+sGray.Render(right), w),
				cut("  "+gradient(smallLogo[2], n), w),
				"",
				legal,
			}
		}
	}
	var out []string
	for _, l := range logo {
		out = append(out, cut("  "+gradient(l, ansi.StringWidth(l)), w))
	}
	return append(out, "", cut("  "+title+"   "+sText.Render(right), w), legal)
}

// bar draws a progress bar. A negative fraction means unknown and shows a
// moving light instead of an invented percentage.
func bar(w int, frac float64, tick int, c lipgloss.Color) string {
	if w < 4 {
		return ""
	}
	if frac < 0 {
		n := max(3, w/5)
		at := tick%(w+n) - n
		var b strings.Builder
		for i := 0; i < w; i++ {
			if i >= at && i < at+n {
				b.WriteString(fg(c).Render("━"))
			} else {
				b.WriteString(sRule.Render("━"))
			}
		}
		return b.String()
	}
	eighths := int(min(1, frac)*float64(w)*8 + 0.5)
	full, part := eighths/8, eighths%8
	s := strings.Repeat("█", full)
	if part > 0 {
		s += string([]rune(" ▏▎▍▌▋▊▉")[part])
		full++
	}
	return lipgloss.NewStyle().Foreground(c).Background(line).Render(s + strings.Repeat(" ", w-full))
}

func cut(s string, w int) string { return ansi.Truncate(s, max(0, w), "…") }

// fit cuts or pads s to exactly w columns.
func fit(s string, w int) string {
	s = cut(s, w)
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func wrap(s string, w int) []string {
	if s == "" || w < 1 {
		return nil
	}
	return strings.Split(ansi.Wrap(s, w, " "), "\n")
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
}

func clock(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func archTag(a catalog.Arch) string {
	switch a {
	case catalog.Native:
		return sGreen.Render("ARM64   ")
	case catalog.Emulated:
		return sWarn.Render("EMULATED")
	}
	return sGray.Render("UNKNOWN ")
}

func archColor(a catalog.Arch) lipgloss.Color {
	switch a {
	case catalog.Native:
		return green
	case catalog.Emulated:
		return amber
	}
	return gray
}

// statusText names a result. The words differ between installs, updates
// and removals.
func statusText(s engine.Status, run engine.Snapshot) (icon, text string, st lipgloss.Style) {
	remove := run.Remove
	switch s {
	case engine.Running:
		if remove {
			return "▶", "Removing", sTitle
		}
		return "▶", "Working", sTitle
	case engine.Done:
		if remove {
			return "✓", "Removed", sGreen
		}
		if run.Update {
			return "✓", "Updated", sGreen
		}
		return "✓", "Installed", sGreen
	case engine.Already:
		if remove {
			return "✓", "Was not installed", sGray
		}
		if run.Update {
			return "✓", "Already up to date", sGray
		}
		return "✓", "Already installed", sGray
	case engine.Failed:
		return "✗", "Failed", sErr
	case engine.Blocked:
		return "!", "Could not run", sWarn
	case engine.NeedsYou:
		return "→", "Needs you", sInfo
	case engine.Restart:
		return "↻", "Waits for a restart", sWarn
	case engine.Canceled:
		return "–", "Not run", sDim
	}
	return "·", "", sDim
}

type key struct{ k, what string }

func footer(w int, keys ...key) string {
	s := " "
	for _, k := range keys {
		p := " " + sKey.Render(k.k) + " " + sGray.Render(k.what) + " "
		if ansi.StringWidth(s)+ansi.StringWidth(p) > w {
			break
		}
		s += p
	}
	return s
}
