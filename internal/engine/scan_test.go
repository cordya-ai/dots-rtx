//go:build !windows

package engine

import (
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/plan"
)

func detect(id, typ string, values ...string) *catalog.Item {
	return &catalog.Item{ID: id, Name: id, Arch: catalog.Native, Detect: &catalog.Detect{Type: typ, Values: values}}
}

func setEntries(t *testing.T, f func() []uninstallEntry) {
	old := uninstallList
	uninstallList = f
	t.Cleanup(func() { uninstallList = old })
}

func entries(e ...uninstallEntry) func() []uninstallEntry {
	return func() []uninstallEntry { return e }
}

func TestScan(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	os.MkdirAll(home+"/tool/bin", 0o755)
	fakes(t, map[string]string{
		"winget": `[ "$1" = export ] && printf '\xef\xbb\xbf{"Sources":[{"Packages":[{"PackageIdentifier":"Git.Git","Version":"2.55"}]},{"Packages":[{"PackageIdentifier":"9NKSQGP7F2NH"}]}]}' > "$3"; exit 1`,
		"npm":    `echo 'npm warn x'; echo '{"dependencies":{"@openai/codex":{"version":"1.2.3"}}}'; exit 1`,
		"uv":     `printf 'ruff v0.9.1\n- ruff\n'`,
		"cargo":  `printf 'eza v0.21.0:\n    eza.exe\n'`,
		"gem":    `printf 'fastlane (2.230.0)\njson (default: 2.9.1)\n'`,
		"code":   `echo ms-vscode-remote.remote-ssh@0.120.0`,
		"docker": `exit 1`,
		"wsl.exe": `if [ "$1" = --list ]; then echo Ubuntu; exit; fi
shift 5
if [ "$1" = id ]; then echo eva; exit; fi
exec "$@"`,
		"dpkg-query": `case "$*" in *tmux*) echo "installed 3.5a-1";; *two*) echo "installed 1"; echo "config-files 2";; *) exit 1;; esac`,
	})
	setEntries(t, entries(uninstallEntry{key: "Steam App 42", name: "Game"}, uninstallEntry{key: "x", name: "NVIDIA CUDA Runtime 13", version: "13.5"}))
	c := &catalog.Catalog{Items: []*catalog.Item{
		detect("git", "winget", "Git.Git"), detect("wa", "winget", "9NKSQGP7F2NH"), detect("no", "winget", "No.No"),
		detect("codex", "npm", "@openai/codex"), detect("ruff", "uv", "ruff"), detect("eza", "cargo", "eza"),
		detect("fl", "gem", "fastlane"), detect("ssh", "vscode", "ms-vscode-remote.remote-ssh"), detect("img", "docker", "a:b"),
		detect("dir", "path", "%USERPROFILE%/tool/*"), detect("nodir", "path", "%USERPROFILE%/other"),
		detect("cuda", "registry", "(?i)^NVIDIA CUDA "), detect("game", "steam", "42"), detect("game4", "steam", "4"),
		detect("cmd", "command", "cargo"), detect("nocmd", "command", "no-such-command"),
		detect("wsl", "distro", "Ubuntu"), detect("tmux", "apt", "tmux"), detect("half", "apt", "one", "two"),
		detect("sh", "wsl", "command -v bash"), detect("nosh", "wsl", "command -v nosuch"), detect("wv", "wsl", "echo uv 0.9"),
	}}
	got, problems := (&Real{}).Scan(c, nil)
	want := map[string]string{"git": "2.55", "wa": "", "codex": "1.2.3", "ruff": "0.9.1", "eza": "0.21.0", "fl": "2.230.0",
		"ssh": "0.120.0", "dir": "", "cuda": "13.5", "game": "", "cmd": "", "wsl": "", "tmux": "3.5a-1", "sh": "", "wv": "0.9"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if len(problems) != 1 { // docker is there but does not answer
		t.Errorf("%v", problems)
	}
}

func TestProgram(t *testing.T) {
	for in, want := range map[string][2]string{
		`"C:\Program Files\A b\u.exe" /S`:             {`C:\Program Files\A b\u.exe`, "/S"},
		`C:\Program Files\A b\u.exe /S`:               {`C:\Program Files\A b\u.exe`, "/S"},
		`C:\x.exe.d\u.EXE`:                            {`C:\x.exe.d\u.EXE`, ""},
		`MsiExec.exe /X{A}`:                           {`MsiExec.exe`, "/X{A}"},
		`C:\Windows\rundll32.exe "C:\N\NVI2.DLL",U X`: {`C:\Windows\rundll32.exe`, `"C:\N\NVI2.DLL",U X`},
	} {
		if e, r := program(in); e != want[0] || r != want[1] {
			t.Errorf("%s -> %q %q", in, e, r)
		}
	}
}

func remove(t *testing.T, step catalog.Step) ItemState {
	t.Helper()
	p := &plan.Plan{Remove: true, Entries: []plan.Entry{{Item: &catalog.Item{ID: "a", Name: "a", Arch: catalog.Emulated, Admin: "forbidden", Remove: []catalog.Step{step}}}}}
	dir := t.TempDir()
	e := New(p, NewReal(dir), NewStore(dir, true, []string{"a"}))
	e.Start()
	return until(t, e, "end", finished).Items[0]
}

func TestRegistryRemove(t *testing.T) {
	goneWait, goneTries = 5*time.Millisecond, 3
	d := fakes(t, map[string]string{"u.exe": `echo "$@" >> $D/calls`, "msiexec.exe": `echo "msi $@" >> $D/calls`})
	st := catalog.Step{Type: "registry-remove", Match: "^App"}

	setEntries(t, entries())
	if s := remove(t, st); s.Status != Already {
		t.Errorf("absent: %+v", s)
	}

	setEntries(t, entries(uninstallEntry{key: "k", name: "App 1", command: "u.exe /ask", quiet: "u.exe /S"},
		uninstallEntry{key: "{G}", name: "App 2", command: "MsiExec.exe /I{G}", msi: true}, uninstallEntry{key: "z", name: "Other", command: "u.exe no"}))
	if s := remove(t, st); s.Status != NeedsYou { // still listed afterwards
		t.Errorf("%+v", s)
	}
	b, _ := os.ReadFile(d + "/calls")
	if string(b) != "/S\nmsi /x {G} /qn /norestart\n" {
		t.Errorf("ran %q", b)
	}

	setEntries(t, func() []uninstallEntry {
		if now, _ := os.ReadFile(d + "/calls"); len(now) > len(b) {
			return nil
		}
		return []uninstallEntry{{key: "k", name: "App", command: `u.exe "C:\N\NVI2.DLL",U X`}}
	})
	if s := remove(t, st); s.Status != Done {
		t.Errorf("%+v", s)
	}
}

func TestWingetRemove(t *testing.T) {
	d := fakes(t, map[string]string{"winget": `echo "$@" > $D/call`})
	if s := remove(t, catalog.Step{Type: "winget-remove", ID: "A.B"}); s.Status != Done {
		t.Fatalf("%+v", s)
	}
	b, _ := os.ReadFile(d + "/call")
	if string(b) != "uninstall --exact --id A.B --source winget --silent --accept-source-agreements --disable-interactivity\n" {
		t.Fatalf("%s", b)
	}
}

// Only the text is checked here. No test hands a dangerous path to the code
// that deletes.
func TestDeletable(t *testing.T) {
	t.Setenv("USERPROFILE", "/fake/users/eva")
	for _, p := range []string{"%USERPROFILE%", "/", "/fake", "/fake/users", "%MISSING_VAR%/x", "relative", "%USERPROFILE%/x/.."} {
		if q, err := deletable(p); err == nil {
			t.Errorf("%s would delete %s", p, q)
		}
	}
	if q, err := deletable("%USERPROFILE%/x"); err != nil || q != "/fake/users/eva/x" {
		t.Errorf("%q %v", q, err)
	}
}

func TestDeleteStep(t *testing.T) {
	dir := t.TempDir() + "/app"
	os.MkdirAll(dir+"/bin", 0o755)
	if s := remove(t, catalog.Step{Type: "delete", Paths: []string{dir}}); s.Status != Done {
		t.Errorf("%+v", s)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("still there")
	}
}
