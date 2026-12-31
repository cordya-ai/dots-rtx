package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

const byHand = "Remove it from Windows Settings, under Installed apps"

func wingetRemove(j *Job, s catalog.Step) error {
	src := s.Source
	if src == "" {
		src = "winget"
	}
	j.Report(Installing, -1)
	code, _, err := run(j, command{name: "winget", args: []string{"uninstall", "--exact", "--id", s.ID, "--source", src,
		"--silent", "--accept-source-agreements", "--disable-interactivity"}, line: func(t string) { j.Logf("%s", t) }})
	if err != nil {
		return explainStart("winget", err)
	}
	c := uint32(code)
	switch {
	case c == 0:
		return nil
	case rebootCode(c):
		j.WantReboot()
		return nil
	case c == 0x8A150014: // no installed package matches
		return &stop{Already, ""}
	case c == 0x8A150016: // several match
		return stopf(NeedsYou, "Several versions are installed. "+byHand)
	}
	if e := wingetCodes[c]; e != nil {
		return e
	}
	return stopf(Failed, "winget stopped with code 0x%08X. %s", c, byHand)
}

// uninstallEntry is one program in the Windows list of installed apps.
type uninstallEntry struct {
	key, name, version, command, quiet string
	msi                                bool
}

// removal returns the command line that removes the program, and whether it
// runs without asking anything.
func (e uninstallEntry) removal() (line string, silent bool) {
	switch {
	case e.quiet != "":
		return e.quiet, true
	case e.msi && strings.HasPrefix(e.key, "{"):
		return "msiexec.exe /x " + e.key + " /qn /norestart", true
	case strings.Contains(strings.ToUpper(e.command), "NVI2.DLL"):
		return e.command + " -silent", true
	}
	return e.command, false
}

// program finds the executable in a command line from the registry, which may
// hold spaces without quotes.
func program(line string) (exe, rest string) {
	line = strings.TrimSpace(line)
	if t, ok := strings.CutPrefix(line, `"`); ok {
		exe, rest, _ = strings.Cut(t, `"`)
		return exe, strings.TrimSpace(rest)
	}
	low := strings.ToLower(line)
	for at := 0; ; {
		i := strings.Index(low[at:], ".exe")
		if i < 0 {
			break
		}
		at += i + 4
		if at == len(line) || line[at] == ' ' {
			return line[:at], strings.TrimSpace(line[at:])
		}
	}
	exe, rest, _ = strings.Cut(line, " ")
	return exe, strings.TrimSpace(rest)
}

func findEntries(re *regexp.Regexp) (out []uninstallEntry) {
	for _, e := range uninstallList() {
		if re.MatchString(e.name) {
			out = append(out, e)
		}
	}
	return
}

var goneWait, goneTries = time.Second, 60

func registryRemove(j *Job, match string) error {
	re, err := regexp.Compile(match)
	if err != nil {
		return err
	}
	found := findEntries(re)
	if len(found) == 0 {
		return &stop{Already, ""}
	}
	tried := map[string]bool{}
	for {
		// One uninstaller often takes related entries with it, so look again
		// each time.
		var e *uninstallEntry
		for _, f := range findEntries(re) {
			if !tried[f.key] {
				e = &f
				break
			}
		}
		if e == nil {
			break
		}
		tried[e.key] = true
		line, silent := e.removal()
		if line == "" {
			return stopf(NeedsYou, "%s has no uninstaller. %s", e.name, byHand)
		}
		exe, rest := program(line)
		j.Logf("Removing %s", e.name)
		j.Report(Installing, -1)
		if !silent {
			j.Report(Waiting, -1)
			j.Logf("Answer the questions in its own window")
		}
		code, _, err := run(j, command{name: exe, raw: strings.TrimSpace(`"` + exe + `" ` + rest), line: func(t string) { j.Logf("%s", t) }})
		if err != nil {
			return explainStart(filepath.Base(exe), err)
		}
		if rebootCode(uint32(code)) {
			j.WantReboot()
		} else if code != 0 {
			return stopf(Failed, "Its uninstaller stopped with code %d. %s", code, byHand)
		}
		// Many uninstallers go on in the background after they return.
		for i := 0; ; i++ {
			still := false
			for _, f := range findEntries(re) {
				still = still || f.key == e.key
			}
			if !still {
				break
			}
			if i == goneTries {
				j.Warnf("%s is still in the list of installed apps", e.name)
				break
			}
			if err := j.sleep(goneWait); err != nil {
				return err
			}
		}
	}
	if left := findEntries(re); len(left) > 0 {
		return stopf(NeedsYou, "%s is still listed. %s", left[0].name, byHand)
	}
	return nil
}

var percentVar = regexp.MustCompile(`%([A-Za-z_()0-9]+)%`)

func expand(p string) string {
	return percentVar.ReplaceAllStringFunc(p, func(m string) string {
		if v := os.Getenv(m[1 : len(m)-1]); v != "" {
			return v
		}
		return m
	})
}

// deletable resolves a path from the catalog and refuses anything that could
// not be a folder this app created: it only looks at the text.
func deletable(p string) (string, error) {
	q := filepath.Clean(expand(p))
	home := filepath.Clean(expand("%USERPROFILE%"))
	if strings.Contains(q, "%") || !filepath.IsAbs(q) || filepath.Dir(q) == q || strings.EqualFold(q, home) ||
		strings.HasPrefix(strings.ToLower(home), strings.ToLower(q)+string(filepath.Separator)) {
		return "", fmt.Errorf("refused to delete %q", q)
	}
	return q, nil
}

// deletePaths removes folders that this app created itself.
func deletePaths(j *Job, paths []string) error {
	j.Report(Installing, -1)
	gone := true
	for _, raw := range paths {
		p, err := deletable(raw)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		gone = false
		j.Logf("Deleting %s", p)
		if err := os.RemoveAll(p); err != nil {
			return fmt.Errorf("could not delete everything: %w", err)
		}
	}
	if gone {
		return &stop{Already, ""}
	}
	return nil
}
