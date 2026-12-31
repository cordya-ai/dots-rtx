//go:build !windows

package engine

import (
	"os"
	"strings"
	"testing"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/plan"
)

func TestLogLevels(t *testing.T) {
	fakes(t, map[string]string{"winget": `[ "$4" = Bad ] && { echo reason; exit 7; }; echo fine-output`})
	items := []*catalog.Item{item("good", catalog.Native, nil, wg("Good")), item("bad", catalog.Native, nil, wg("Bad")),
		item("needs", catalog.Native, []string{"bad"}, wg("X"))}
	for _, c := range []struct {
		level          Level
		want, unwanted []string
	}{
		{LogFull, []string{"level: full", "fine-output", "good: done", "reason", "ERROR bad: failed", "WARNING needs: blocked"}, []string{"Last output"}},
		{LogWarning, []string{"level: warning", "ERROR bad: failed", "Last output", "reason", "WARNING needs: blocked"}, []string{"fine-output", "good: done"}},
		{LogErrors, []string{"level: errors", "ERROR bad: failed", "reason"}, []string{"fine-output", "good: done", "needs: blocked"}},
	} {
		p := &plan.Plan{}
		for _, i := range items {
			p.Entries = append(p.Entries, plan.Entry{Item: i})
		}
		dir := t.TempDir()
		e := New(p, NewReal(dir), NewStore(dir, false, []string{"good", "bad", "needs"}))
		e.SetLogLevel(c.level)
		e.Start()
		s := until(t, e, "end", finished)
		b, err := os.ReadFile(e.LogPath())
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range c.want {
			if !strings.Contains(string(b), w) {
				t.Errorf("%s: missing %q in\n%s", c.level, w, b)
			}
		}
		for _, w := range c.unwanted {
			if strings.Contains(string(b), w) || (w != "Last output" && strings.Contains(strings.Join(s.Log, "\n"), w)) {
				t.Errorf("%s: should not hold %q\n%s", c.level, w, b)
			}
		}
	}
}

func TestSavedLevel(t *testing.T) {
	d := t.TempDir()
	if LoadLevel(d) != LogFull {
		t.Error("default")
	}
	if err := SaveLevel(d, LogErrors); err != nil || LoadLevel(d) != LogErrors {
		t.Error(err)
	}
	if _, err := ParseLevel("loud"); err == nil {
		t.Error("accepted loud")
	}
}
