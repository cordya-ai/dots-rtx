//go:build !windows

package engine

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/plan"
)

// Portuguese on purpose, as in the other winget tests.
const upgradeTable = `
echo "$@" >> $D/calls
[ "$1" = upgrade ] && [ "$2" = --exact ] && exit 0
printf '   - \r   \\ \r'
printf 'Nome                 ID                 Vers\303\243o      Dispon\303\255vel Origem\r\n'
printf -- '------------------------------------------------------------------\r\n'
for i in $(seq 60); do printf 'Outro %s    Outro.App%s   1 2 winget\r\n' $i $i; done
printf 'Git                  Git.Git            2.55.0      2.56.1     winget\r\n'
printf 'Um App (x64) 3.1     Um.App             < 3.1 beta  3.2        winget\r\n'
printf 'WhatsApp             9NKSQGP7F2NH       2.1         2.2        msstore\r\n'
printf '3 atualiza\303\247\303\265es dispon\303\255veis.\r\n'
`

func TestUpdates(t *testing.T) {
	d := fakes(t, map[string]string{
		"winget": upgradeTable,
		"npm":    `echo '{"vercel":{"current":"50.1.0","wanted":"51.0.0","latest":"51.0.0"},"newman":{"current":"6.0.0","latest":"6.0.0"}}'; exit 1`,
		"uv":     `printf 'httpie v3.2.2 [latest: 3.2.4]\n- http\n'`,
		"gem":    `echo 'fastlane (2.230.0 < 2.231.1)'`,
		"cargo":  `[ "$6" = eza ] && echo 'eza = "0.23.5"    # ls'; [ "$6" = procs ] && echo 'procs = "0.14.0"  # ps'; exit 0`,
		"wsl.exe": `if [ "$1" = --list ]; then echo Ubuntu; exit; fi
printf 'Listing...\ngdb/noble-updates 15.1-1 arm64 [upgradable from: 15.0-1]\n=end=\n'`,
	})
	wgItem := func(id, pkg string) *catalog.Item {
		it := detect(id, "winget", pkg)
		it.Steps = []catalog.Step{wg(pkg)}
		return it
	}
	with := func(id, det, value, step string) *catalog.Item {
		it := detect(id, det, value)
		it.Steps = []catalog.Step{{Type: step, Script: "x"}}
		return it
	}
	c := &catalog.Catalog{Items: []*catalog.Item{
		wgItem("git", "Git.Git"), wgItem("um", "Um.App"), wgItem("wa", "9NKSQGP7F2NH"), wgItem("same", "Same.App"), wgItem("absent", "Outro.App5"),
		with("vercel", "npm", "vercel", "ps"), with("newman", "npm", "newman", "ps"), with("httpie", "uv", "httpie", "ps"), with("fl", "gem", "fastlane", "ps"),
		with("eza", "cargo", "eza", "ps"), with("procs", "cargo", "procs", "ps"), with("gdb", "apt", "gdb", "wsl"), with("bison", "apt", "bison", "wsl"),
	}}
	installed := map[string]string{"git": "2.55.0", "um": "", "wa": "2.1", "same": "1", "vercel": "50.1.0", "newman": "6.0.0", "httpie": "3.2.2",
		"fl": "2.230.0", "eza": "0.23.4", "procs": "0.14", "gdb": "15.0-1", "bison": "3"}
	got, problems := (&Real{}).Updates(c, installed, nil)
	want := map[string]string{"git": "2.56.1", "um": "3.2", "wa": "2.2", "vercel": "51.0.0", "httpie": "3.2.4", "fl": "2.231.1", "eza": "0.23.5", "gdb": "15.1-1"}
	if !reflect.DeepEqual(got, want) || len(problems) > 0 {
		t.Errorf("got  %v %v\nwant %v", got, problems, want)
	}

	// The update itself asks winget for an upgrade, and does not care that
	// something it needs failed.
	git := c.Items[0]
	git.Needs = []string{"bad"}
	bad := item("bad", catalog.Native, nil, catalog.Step{Type: "ps", Script: "x"})
	bad.Detect = &catalog.Detect{Type: "npm", Values: []string{"x"}}
	dir := t.TempDir()
	p := &plan.Plan{Update: true, Entries: []plan.Entry{{Item: bad}, {Item: git}}}
	e := New(p, NewReal(dir), NewStoreFor(dir, p, []string{"bad", "git"}))
	e.Start()
	s := until(t, e, "end", finished)
	if s.Items[0].Status != Failed || s.Items[1].Status != Done {
		t.Fatalf("%+v", s.Items)
	}
	if st := OpenStore(dir); st == nil || !st.Update() {
		t.Fatal("not saved as an update")
	}
	calls, _ := os.ReadFile(d + "/calls")
	if !strings.Contains(string(calls), "upgrade --exact --id Git.Git --source winget --silent --accept-package-agreements") {
		t.Fatalf("%s", calls)
	}
}

func TestUpgradeRow(t *testing.T) {
	known := func(s string) bool { return s == "a.b" }
	for in, want := range map[string]string{
		"App A.B 1.0 2.0 winget": "2.0", "App A.B 1.0 2.0": "2.0", "A.B A.B < 1.0 2.0 winget": "2.0",
		"App A.B 1.0 winget": "", "App A.B 1.0": "", "App A.Bc 1 2 winget": "", "A.B": "", "": "",
	} {
		if _, got := upgradeRow(in, known); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestNewerVersion(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"1.10", "1.9", true}, {"1.2.0", "1.2", false}, {"v2", "1.9", true}, {"1.9", "2", false}, {"2.14.0+cu134", "2.13.1+cu130", true}, {"1", "", false}, {"latest", "1", false}} {
		if got := newerVersion(x.a, x.b); got != x.want {
			t.Errorf("%s over %s: %v", x.a, x.b, got)
		}
	}
}
