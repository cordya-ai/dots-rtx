//go:build !windows

package engine

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/plan"
)

// fakes puts shell scripts named like the Windows tools first on PATH, so the
// real backend runs against them.
func fakes(t *testing.T, scripts map[string]string) string {
	t.Helper()
	d := t.TempDir()
	for n, s := range scripts {
		if err := os.WriteFile(filepath.Join(d, n), []byte("#!/bin/bash\nD="+d+"\n"+s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	return d
}

func item(id string, arch catalog.Arch, needs []string, steps ...catalog.Step) *catalog.Item {
	return &catalog.Item{ID: id, Name: id, Arch: arch, Needs: needs, Steps: steps}
}

func start(t *testing.T, dir string, items ...*catalog.Item) *Engine {
	t.Helper()
	p := &plan.Plan{}
	var ids []string
	for _, i := range items {
		p.Entries = append(p.Entries, plan.Entry{Item: i})
		ids = append(ids, i.ID)
	}
	st := OpenStore(dir)
	if st == nil {
		st = NewStore(dir, false, ids)
	}
	e := New(p, NewReal(dir), st)
	e.Start()
	return e
}

func until(t *testing.T, e *Engine, what string, f func(Snapshot) bool) Snapshot {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if s := e.Snapshot(); f(s) {
			return s
		}
	}
	s := e.Snapshot()
	t.Fatalf("never reached: %s\nitems: %+v\nlog:\n%s", what, s.Items, strings.Join(s.Log, "\n"))
	return s
}

func finished(s Snapshot) bool { return s.Finished }

func wg(id string) catalog.Step { return catalog.Step{Type: "winget", ID: id, Arch: "arm64"} }

// Portuguese on purpose: nothing may depend on English text. The second half
// of the download repaints only the changed characters, as Windows does.
const slowWinget = `
echo "$@" >> $D/calls
printf 'Encontrado App [App.Id] Versao 1.0\r\n'
printf 'Baixando \033[36mhttps://example.com/app.exe\033[0m\r\n'
for i in $(seq 10 29); do printf '\r  \033[32m██████▒▒▒▒\033[0m  %s.0 MB / 40.0 MB' $i; echo $i > $D/at; sleep 0.05; done
printf '\033[3;15H30'; sleep 0.3
printf '\r\033[K\r\nHash do instalador verificado com exito\r\nIniciando a instalacao do pacote...\r\n'
touch $D/installing; sleep 0.6; touch $D/installed
printf 'Instalado com exito\r\n'
`

func TestWingetProgressAndPauseWhileDownloading(t *testing.T) {
	d := fakes(t, map[string]string{"winget": slowWinget})
	e := start(t, t.TempDir(), item("a", catalog.Native, nil, wg("App.Id")))
	until(t, e, "bytes", func(s Snapshot) bool {
		return s.Items[0].Phase == Downloading && s.Items[0].Cur >= 14<<20 && s.Items[0].Total == 40<<20
	})
	e.Pause()
	until(t, e, "holding", func(s Snapshot) bool { return s.Holding })
	a, _ := os.ReadFile(d + "/at")
	time.Sleep(300 * time.Millisecond)
	if b, _ := os.ReadFile(d + "/at"); !bytes.Equal(a, b) {
		t.Fatalf("still downloading while paused: %s -> %s", a, b)
	}
	e.Resume()
	until(t, e, "partial repaint", func(s Snapshot) bool { return s.Items[0].Cur == 30<<20 })
	until(t, e, "install phase", func(s Snapshot) bool { return s.Items[0].Phase == Installing })
	s := until(t, e, "end", finished)
	if s.Items[0].Status != Done {
		t.Fatalf("%+v", s.Items[0])
	}
	calls, _ := os.ReadFile(d + "/calls")
	if want := "install --exact --id App.Id --source winget --architecture arm64 --silent"; !strings.HasPrefix(string(calls), want) {
		t.Fatalf("called with %s", calls)
	}
}

func TestPauseWhileInstallingFinishesFirst(t *testing.T) {
	d := fakes(t, map[string]string{"winget": slowWinget})
	e := start(t, t.TempDir(), item("a", catalog.Native, nil, wg("A")), item("b", catalog.Native, nil, wg("B")))
	until(t, e, "install phase", func(s Snapshot) bool { return s.Items[0].Phase == Installing })
	e.Pause()
	s := until(t, e, "holding", func(s Snapshot) bool { return s.Holding })
	if _, err := os.Stat(d + "/installed"); err != nil || s.Items[0].Status != Done || s.Items[1].Status != Pending {
		t.Fatalf("paused at the wrong moment: %v %+v", err, s.Items)
	}
	e.Resume()
	until(t, e, "end", func(s Snapshot) bool { return s.Finished && s.Items[1].Status == Done })
}

func TestCancel(t *testing.T) {
	for _, c := range []struct {
		name          string
		phase         Phase
		pauseFirst    bool
		force         bool
		status        Status
		fileInstalled bool
	}{
		{"while downloading", Downloading, false, false, Canceled, false},
		{"while paused", Downloading, true, false, Canceled, false},
		{"while installing", Installing, false, false, Done, true},
		{"forced while installing", Installing, false, true, Canceled, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := fakes(t, map[string]string{"winget": slowWinget})
			e := start(t, t.TempDir(), item("a", catalog.Native, nil, wg("A")), item("b", catalog.Native, nil, wg("B")))
			until(t, e, "phase", func(s Snapshot) bool { return s.Items[0].Phase == c.phase })
			if c.pauseFirst {
				e.Pause()
				until(t, e, "holding", func(s Snapshot) bool { return s.Holding })
			}
			e.Cancel(c.force)
			s := until(t, e, "end", finished)
			time.Sleep(100 * time.Millisecond)
			_, err := os.Stat(d + "/installed")
			if s.Items[0].Status != c.status || s.Items[1].Status != Canceled || (err == nil) != c.fileInstalled {
				t.Fatalf("installed=%v %+v", err == nil, s.Items)
			}
		})
	}
}

func TestWingetExitCodes(t *testing.T) {
	retryWait = time.Millisecond
	// Exit codes above 255 do not exist on Linux, so test the mapping itself.
	for code, want := range map[uint32]Status{0x8A150061: Already, 0x8A15002B: Already, 0x8A15010A: Restart, 0x8A150056: Blocked} {
		s, ok := wingetCodes[code].(*stop)
		if !ok || s.status != want {
			t.Errorf("0x%08X: %v", code, wingetCodes[code])
		}
	}
	if !rebootCode(3010) || !rebootCode(0x8A150109) || !tryAgainCode(0x8A150008) {
		t.Error("restart or retry codes")
	}
	fakes(t, map[string]string{"winget": "exit 7"})
	e := start(t, t.TempDir(), item("a", catalog.Native, nil, wg("A")), item("b", catalog.Native, []string{"a"}, wg("B")))
	s := until(t, e, "end", finished)
	if s.Items[0].Status != Failed || s.Items[1].Status != Blocked {
		t.Fatalf("%+v", s.Items)
	}
}

func TestDownload(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	sum := md5.Sum(body)
	var ranges []string
	slow := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login.zip" {
			w.Header().Set("Content-Type", "text/html")
			return
		}
		ranges = append(ranges, r.Header.Get("Range"))
		w.Header().Set("ETag", `"v1"`)
		var rs = bytes.NewReader(body)
		if slow {
			http.ServeContent(&slowWriter{w}, r, "", time.Time{}, rs)
		} else {
			http.ServeContent(w, r, "", time.Time{}, rs)
		}
	}))
	defer srv.Close()
	d := fakes(t, map[string]string{"msiexec.exe": `echo "$@" > $D/msi; cp "$2" $D/got`})
	st := catalog.Step{Type: "download", URL: srv.URL + "/a.msi", MD5: hex.EncodeToString(sum[:])}

	e := start(t, t.TempDir(), item("a", catalog.Native, nil, st))
	until(t, e, "some bytes", func(s Snapshot) bool { return s.Items[0].Cur > 200<<10 })
	e.Pause()
	at := until(t, e, "holding", func(s Snapshot) bool { return s.Holding }).Items[0].Cur
	time.Sleep(200 * time.Millisecond)
	if now := e.Snapshot().Items[0].Cur; now != at {
		t.Fatalf("moved while paused: %d -> %d", at, now)
	}
	slow = false
	e.Resume()
	s := until(t, e, "end", finished)
	got, _ := os.ReadFile(d + "/got")
	if s.Items[0].Status != Done || !bytes.Equal(got, body) {
		t.Fatalf("%+v, %d bytes", s.Items[0], len(got))
	}
	if len(ranges) != 2 || ranges[0] != "" || ranges[1] == "" {
		t.Fatalf("did not continue the partial file: %q", ranges)
	}

	st.MD5 = strings.Repeat("0", 32)
	os.Remove(d + "/msi")
	s = until(t, start(t, t.TempDir(), item("a", catalog.Native, nil, st)), "end", finished)
	if _, err := os.Stat(d + "/msi"); err == nil || s.Items[0].Status != Failed {
		t.Fatalf("ran a file with a wrong checksum: %+v", s.Items[0])
	}

	login := catalog.Step{Type: "archive", URL: srv.URL + "/login.zip", Dest: t.TempDir()}
	s = until(t, start(t, t.TempDir(), item("a", catalog.Native, nil, login)), "end", finished)
	if s.Items[0].Status != NeedsYou {
		t.Fatalf("%+v", s.Items[0])
	}
}

type slowWriter struct{ http.ResponseWriter }

func (w *slowWriter) Write(b []byte) (int, error) {
	n := 0
	for len(b) > 0 {
		k := min(len(b), 16<<10)
		m, err := w.ResponseWriter.Write(b[:k])
		n += m
		if err != nil {
			return n, err
		}
		w.ResponseWriter.(http.Flusher).Flush()
		time.Sleep(10 * time.Millisecond)
		b = b[k:]
	}
	return n, nil
}

func TestUnsignedDownloadIsNotRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte("x"))
	}))
	defer srv.Close()
	d := fakes(t, map[string]string{"powershell.exe": "echo NotSigned", "msiexec.exe": "touch $D/ran"})
	s := until(t, start(t, t.TempDir(), item("a", catalog.Native, nil, catalog.Step{Type: "download", URL: srv.URL + "/a.msi"})), "end", finished)
	if _, err := os.Stat(d + "/ran"); err == nil || s.Items[0].Status != NeedsYou {
		t.Fatalf("%+v", s.Items[0])
	}
}

func TestUnzipRefusesEscapes(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x.zip")
	w, _ := os.Create(f)
	z := zip.NewWriter(w)
	z.Create("../evil")
	z.Close()
	w.Close()
	e := New(&plan.Plan{Entries: []plan.Entry{{Item: item("a", catalog.Native, nil)}}}, nil, NewStore("", false, nil))
	j := &Job{e: e, control: e.ctl}
	if err := unzip(j, f, t.TempDir()); err == nil {
		t.Fatal("accepted ../evil")
	}
}

const fakeWSL = `
if [ "$1" = --list ]; then printf 'U\0b\0u\0n\0t\0u\0\r\0\n\0'; exit; fi
echo "$2 $4" >> $D/users; shift 5
if [ "$1" = uname ]; then echo "6.6.0-microsoft-standard-WSL2 aarch64"; exit; fi
if [ "$1" = id ]; then echo evandro; exit; fi
exec "$@"
`

func TestWSLSteps(t *testing.T) {
	d := fakes(t, map[string]string{"wsl.exe": fakeWSL})
	out := filepath.Join(d, "out")
	quoting := `x="it's \"quoted\" & \$HOME"; . /etc/os-release
echo 'pmstatus:gdb:42.5:Unpacking gdb'
sleep 0.3
printf '%s|%s' "$x" "${ID//./}" > ` + out
	e := start(t, t.TempDir(),
		item("wsl", catalog.Native, nil, catalog.Step{Type: "builtin", Name: "wsl-install"}),
		item("a", catalog.Native, []string{"wsl"}, catalog.Step{Type: "wsl", Script: quoting}),
		item("b", catalog.Native, []string{"wsl"}, catalog.Step{Type: "wsl", Root: true, Script: "false | true\necho no"}))
	until(t, e, "apt percentage", func(s Snapshot) bool { return s.Items[1].Frac == 0.425 })
	s := until(t, e, "end", finished)
	b, _ := os.ReadFile(out)
	if !strings.HasPrefix(string(b), `it's "quoted" & $HOME|`) {
		t.Errorf("script changed on the way: %q", b)
	}
	users, _ := os.ReadFile(d + "/users")
	if !strings.Contains(string(users), "Ubuntu evandro") {
		t.Errorf("did not use the Ubuntu account:\n%s", users)
	}
	if s.Items[0].Status != Already || s.Items[1].Status != Done || s.Items[2].Status != Failed {
		t.Errorf("%+v", s.Items)
	}
}

func TestForcedStopReachesLinux(t *testing.T) {
	d := fakes(t, map[string]string{"wsl.exe": fakeWSL})
	e := start(t, t.TempDir(), item("a", catalog.Native, nil, catalog.Step{Type: "wsl", Root: true,
		Script: "touch " + d + "/on; (sleep 1; touch " + d + "/survived) & wait"}))
	until(t, e, "script running", func(Snapshot) bool { _, err := os.Stat(d + "/on"); return err == nil })
	e.Cancel(true)
	until(t, e, "end", finished)
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(d + "/survived"); err == nil {
		t.Fatal("a Linux process outlived the forced stop")
	}
}

func TestEmulatedWaitsForRestartThenResumes(t *testing.T) {
	d := fakes(t, map[string]string{"winget": "echo $4 >> $D/calls", "wsl.exe": `[ -f $D/restarted ] || exit 1` + fakeWSL})
	dir := t.TempDir()
	items := []*catalog.Item{
		item("wsl", catalog.Native, nil, catalog.Step{Type: "builtin", Name: "wsl-install"}),
		item("docker", catalog.Native, []string{"wsl"}, wg("Docker")),
		item("git", catalog.Native, nil, wg("Git")),
		item("steam", catalog.Emulated, nil, wg("Steam")),
	}
	os.WriteFile(filepath.Join(d, "wsl.exe"), []byte("#!/bin/bash\nD="+d+"\nif [ ! -f $D/restarted ]; then [ \"$1\" = --install ]; exit; fi\n"+fakeWSL), 0o755)
	e := start(t, dir, items...)
	s := until(t, e, "question", func(s Snapshot) bool { return s.AskContinue })
	if s.Items[0].Status != Restart || s.Items[1].Status != Restart || s.Items[2].Status != Done || s.Items[3].Status != Pending {
		t.Fatalf("%+v", s.Items)
	}
	e.Cancel(false)
	until(t, e, "end", finished)

	os.WriteFile(filepath.Join(d, "restarted"), nil, 0o644)
	st := OpenStore(dir)
	if st == nil || len(st.Selected()) != 4 {
		t.Fatal("the run was not saved")
	}
	e = start(t, dir, items...)
	s = until(t, e, "end", finished)
	for _, it := range s.Items {
		if !it.Status.OK() {
			t.Errorf("%+v", it)
		}
	}
	calls, _ := os.ReadFile(d + "/calls")
	if string(calls) != "Git\nDocker\nSteam\n" {
		t.Errorf("order: %q", calls)
	}
	if OpenStore(dir) != nil {
		t.Error("a complete run should be forgotten")
	}
}

func TestDockerPullRestartsAfterPause(t *testing.T) {
	d := fakes(t, map[string]string{"docker": `
[ "$1" = info ] && exit 0
echo x >> $D/pulls
echo "aa: Pulling fs layer"; echo "bb: Pulling fs layer"; echo "aa: Pull complete"
[ $(wc -l < $D/pulls) = 1 ] && sleep 30
echo "bb: Pull complete"`})
	e := start(t, t.TempDir(), item("a", catalog.Native, nil, catalog.Step{Type: "docker", Image: "x"}))
	until(t, e, "half", func(s Snapshot) bool { return s.Items[0].Frac == 0.5 })
	e.Pause()
	until(t, e, "holding", func(s Snapshot) bool { return s.Holding })
	e.Resume()
	s := until(t, e, "end", finished)
	p, _ := os.ReadFile(d + "/pulls")
	if s.Items[0].Status != Done || strings.Count(string(p), "x") != 2 {
		t.Fatalf("%+v %q", s.Items[0], p)
	}
}
