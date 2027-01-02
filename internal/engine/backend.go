package engine

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

// Real installs things on this computer.
type Real struct {
	dir    string // downloads and temporary scripts
	distro string // the Ubuntu distribution, once known
	user   string // its first user, once known
}

func NewReal(dataDir string) *Real { return &Real{dir: filepath.Join(dataDir, "downloads")} }

func (r *Real) Elevated() bool { return Elevated() }

func (r *Real) Step(j *Job, s catalog.Step) error {
	refreshPath()
	switch s.Type {
	case "winget":
		return r.winget(j, s)
	case "download":
		f, err := download(j, r.dir, s.URL, sums{md5: s.MD5})
		if err != nil {
			return err
		}
		if s.MD5 == "" {
			if err := checkSignature(j, f); err != nil {
				return err
			}
		}
		return r.runInstaller(j, f, s.Args)
	case "archive":
		f, err := download(j, r.dir, s.URL, sums{})
		if err != nil {
			return err
		}
		if err := unzip(j, f, s.Dest); err != nil {
			return err
		}
		os.Remove(f)
		return nil
	case "github":
		return r.github(j, s)
	case "ps":
		return r.powershell(j, s)
	case "wsl":
		return r.wsl(j, s)
	case "docker":
		return r.docker(j, s.Image)
	case "winget-remove":
		return wingetRemove(j, s)
	case "registry-remove":
		return registryRemove(j, s.Match)
	case "delete":
		return deletePaths(j, s.Paths)
	case "page":
		if err := Open(s.URL); err != nil {
			return err
		}
		return stopf(NeedsYou, "%s", s.Hint)
	case "builtin":
		switch s.Name {
		case "driver-check":
			return driverCheck(j)
		case "wsl-install":
			return r.wslInstall(j)
		case "wsl-user":
			return r.wslUser(j)
		}
	}
	return fmt.Errorf("unknown step %s", s.Type)
}

// --- winget

// Exit codes from microsoft/winget-cli, doc/windows/package-manager/winget/returnCodes.md.
var wingetCodes = map[uint32]error{
	0x8A15002B: &stop{Already, ""},
	0x8A150061: &stop{Already, ""},
	0x8A15010D: &stop{Already, ""},
	0x8A15010E: &stop{Already, ""},
	0x8A150010: errors.New("winget has no installer for this computer"),
	0x8A150011: errors.New("the download does not match the checksum winget has on file, so it was not run. This clears when winget is updated. Retry in a few days"),
	0x8A150014: errors.New("winget no longer lists this package"),
	0x8A150019: &stop{Blocked, "Needs administrator rights. Reopen this app as administrator"},
	0x8A150056: &stop{Blocked, "Its installer refuses administrator mode. Reopen this app normally, then retry"},
	0x8A15003A: errors.New("a policy on this computer blocks it"),
	0x8A15010F: errors.New("a policy on this computer blocks it"),
	0x8A15001B: errors.New("a policy on this computer blocks the Microsoft Store"),
	0x8A15001E: errors.New("the Microsoft Store could not install it. Sign in to the Store, then retry"),
	0x8A150101: errors.New("it is running. Close it, then retry"),
	0x8A150103: errors.New("its files are in use. Close it, then retry"),
	0x8A150105: errors.New("the disk is full"),
	0x8A150107: errors.New("no internet connection"),
	0x8A15010A: &stop{Restart, "Restart Windows, then continue"},
	0x8A15010C: errors.New("the installer was closed or refused"),
	0x8A150113: errors.New("it does not support this computer"),
}

func rebootCode(code uint32) bool {
	switch code {
	case 3010, 1641, 0x8A150109, 0x8A15010B:
		return true
	}
	return false
}

func tryAgainCode(code uint32) bool {
	switch code {
	case 0x8A150008, 0x8A15002E, 0x8A15006B, 0x8A15006D, 0x8A150040, 0x8A150045, 0x8A150102:
		return true
	}
	return false
}

func wingetArgs(s catalog.Step, update bool) []string {
	src := s.Source
	if src == "" {
		src = "winget"
	}
	if update {
		// winget stays with the architecture that is installed, and the
		// override of an install step is not meant for an update.
		return []string{"upgrade", "--exact", "--id", s.ID, "--source", src, "--silent",
			"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
	}
	a := []string{"install", "--exact", "--id", s.ID, "--source", src}
	if s.Arch != "" {
		a = append(a, "--architecture", s.Arch)
	}
	if s.Override != "" {
		a = append(a, "--override", s.Override)
	} else {
		a = append(a, "--silent")
	}
	return append(a, "--no-upgrade", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity")
}

var retryWait = 10 * time.Second

func (r *Real) winget(j *Job, s catalog.Step) error {
	// winget cannot see every copy of an application, and some installers fail
	// when a newer one is there.
	if d := j.Item.Detect; !j.Update && d != nil && d.Type == "path" && pathFound(d.Values) {
		j.Logf("It is already on this computer")
		return &stop{Already, ""}
	}
	for try := 1; ; try++ {
		rd := newWingetReader(j)
		code, frozen, err := run(j, command{name: "winget", args: wingetArgs(s, j.Update), pty: true, pause: suspendDL,
			sink: sinkFunc(rd.Write)})
		if err != nil {
			return explainStart("winget", err)
		}
		c := uint32(code)
		if c == 0 {
			return nil
		}
		if rebootCode(c) {
			j.WantReboot()
			return nil
		}
		// A long pause can end the connection, so a frozen download gets
		// another chance too.
		if (tryAgainCode(c) || frozen) && try < 4 {
			j.Warnf("winget stopped with code 0x%08X, trying again", c)
			j.Report(Preparing, -1)
			if err := j.sleep(time.Duration(try) * retryWait); err != nil {
				return err
			}
			continue
		}
		if j.Update {
			switch c {
			case 0x8A15002B, 0x8A150014, 0x8A15004F:
				return stopf(NeedsYou, "winget found no update that fits this installation. Update it from the application itself")
			case 0x8A150068:
				return stopf(NeedsYou, "It is pinned in winget. Run winget pin remove, then retry")
			}
		}
		if e := wingetCodes[c]; e != nil {
			return e
		}
		if why := installerReason(rd.log); why != "" {
			return fmt.Errorf("its installer stopped: %s", why)
		}
		return fmt.Errorf("winget stopped with code 0x%08X", c)
	}
}

func explainStart(what string, err error) error {
	if errors.Is(err, ErrCanceled) {
		return err
	}
	return fmt.Errorf("could not run %s: %w", what, err)
}

// --- installers from vendors

func (r *Real) runInstaller(j *Job, file string, args []string) error {
	j.Report(Installing, -1)
	name, log := file, ""
	if strings.EqualFold(filepath.Ext(file), ".msi") {
		log = file + ".log"
		defer os.Remove(log)
		name, args = "msiexec.exe", append([]string{"/i", file, "/qn", "/norestart", "/l*", log}, args...)
	}
	code, _, err := run(j, command{name: name, args: args, line: func(t string) { j.Logf("%s", t) }})
	if err != nil {
		return explainStart(filepath.Base(file), err)
	}
	if rebootCode(uint32(code)) {
		j.WantReboot()
	} else if code != 0 {
		if why := installerReason(log); why != "" {
			return fmt.Errorf("its installer stopped: %s", why)
		}
		return fmt.Errorf("the installer stopped with code %d", code)
	}
	os.Remove(file)
	return nil
}

// checkSignature refuses to run a download that has no published checksum and
// no valid signature.
func checkSignature(j *Job, file string) error {
	j.Report(Preparing, -1)
	out, _, err := output("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"$s = Get-AuthenticodeSignature -LiteralPath '"+strings.ReplaceAll(file, "'", "''")+"'; $s.Status.ToString(); $s.SignerCertificate.Subject")
	if err != nil {
		return fmt.Errorf("could not check the signature: %w", err)
	}
	status, signer, _ := strings.Cut(out, "\n")
	if strings.TrimSpace(status) != "Valid" {
		return stopf(NeedsYou, "The download has no valid signature (%s), so it was not run. It is in %s", strings.TrimSpace(status), file)
	}
	j.Logf("Signed by %s", strings.TrimSpace(signer))
	return nil
}

var githubAPI = "https://api.github.com"

type githubRelease struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func latestRelease(repo string) (rel githubRelease, status string, err error) {
	req, err := http.NewRequest("GET", githubAPI+"/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "dots-rtx")
	res, err := httpClient.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return rel, res.Status, nil
	}
	err = json.NewDecoder(res.Body).Decode(&rel)
	return
}

func (r *Real) github(j *Job, s catalog.Step) error {
	rel, status, err := latestRelease(s.Repo)
	if err != nil {
		return err
	}
	if status != "" {
		return stopf(NeedsYou, "GitHub answered %s. Open the page to download it", status)
	}
	re := regexp.MustCompile(s.Match)
	for _, a := range rel.Assets {
		if !re.MatchString(a.Name) {
			continue
		}
		sha, _ := strings.CutPrefix(a.Digest, "sha256:")
		f, err := download(j, r.dir, a.URL, sums{sha256: sha})
		if err != nil {
			return err
		}
		if sha == "" {
			if err := checkSignature(j, f); err != nil {
				return err
			}
		}
		return r.runInstaller(j, f, s.Args)
	}
	return stopf(NeedsYou, "Release %s has no Windows ARM64 installer that this app recognizes. Open the page to check", rel.Tag)
}

// --- PowerShell

func (r *Real) powershell(j *Job, s catalog.Step) error {
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(r.dir, "step-*.ps1")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	pre := "\ufeff[Console]::OutputEncoding = [Text.Encoding]::UTF8\r\n$ProgressPreference = 'SilentlyContinue'\r\n"
	if !s.Lenient {
		pre += "$ErrorActionPreference = 'Stop'\r\n"
	}
	_, err = f.WriteString(pre + strings.ReplaceAll(s.Script, "\n", "\r\n") + "\r\nif ($LASTEXITCODE) { exit $LASTEXITCODE }\r\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	j.Report(Installing, -1)
	var said reason
	code, _, err := run(j, command{name: "powershell.exe",
		args: []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", f.Name()},
		line: func(t string) { said.add(t); j.Logf("%s", t) }})
	if err != nil {
		return explainStart("PowerShell", err)
	}
	if rebootCode(uint32(code)) {
		j.WantReboot()
		return nil
	}
	if code != 0 {
		return fmt.Errorf("stopped with code %d: %s", code, said)
	}
	return nil
}

// --- driver

func driverCheck(j *Job) error {
	out, code, err := output("nvidia-smi", "--query-gpu=name,driver_version", "--format=csv,noheader")
	if err != nil || code != 0 || out == "" {
		return stopf(NeedsYou, "No working NVIDIA driver found. Install it from the page, then restart")
	}
	j.Logf("Found %s", out)
	return &stop{Already, ""}
}

// --- WSL

func findDistro() string {
	out, code, err := output("wsl.exe", "--list", "--quiet")
	if err != nil || code != 0 {
		return ""
	}
	found := ""
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l == "Ubuntu" {
			return l
		}
		if found == "" && strings.HasPrefix(l, "Ubuntu") {
			found = l
		}
	}
	return found
}

func (r *Real) wslInstall(j *Job) error {
	log := func(t string) { j.Logf("%s", t) }
	had := findDistro()
	if had == "" {
		j.Report(Installing, -1)
		code, _, err := run(j, command{name: "wsl.exe", args: []string{"--install", "--no-launch", "-d", "Ubuntu"}, line: log})
		if err != nil {
			return explainStart("WSL", err)
		}
		if code != 0 && !rebootCode(uint32(code)) {
			return fmt.Errorf("wsl --install stopped with code %d", code)
		}
	}
	distro := findDistro()
	if distro == "" {
		return stopf(Restart, "Restart Windows to finish turning on WSL, then continue")
	}
	out, code, err := output("wsl.exe", "-d", distro, "-u", "root", "--exec", "uname", "-mr")
	if err != nil || code != 0 {
		j.Logf("%s", out)
		return stopf(Restart, "Ubuntu does not start yet. Restart Windows, then continue")
	}
	j.Logf("%s: %s", distro, out)
	if !strings.Contains(out, "aarch64") {
		return fmt.Errorf("%s is not ARM64 Linux (%s)", distro, out)
	}
	if !strings.Contains(out, "WSL2") {
		return fmt.Errorf("%s runs under WSL 1. Run: wsl --set-version %s 2", distro, distro)
	}
	r.distro = distro
	if had != "" {
		return &stop{Already, ""}
	}
	return nil
}

func (r *Real) needDistro() error {
	if r.distro == "" {
		if r.distro = findDistro(); r.distro == "" {
			return stopf(Blocked, "Ubuntu is not installed in WSL")
		}
	}
	return nil
}

func (r *Real) findUser() string {
	if r.user == "" {
		out, code, err := output("wsl.exe", "-d", r.distro, "-u", "root", "--exec", "id", "-un", "1000")
		if err == nil && code == 0 {
			r.user = strings.TrimSpace(out)
		}
	}
	return r.user
}

var userWait = 3 * time.Second

func (r *Real) wslUser(j *Job) error {
	if err := r.needDistro(); err != nil {
		return err
	}
	if r.findUser() != "" {
		j.Logf("Ubuntu account: %s", r.user)
		return &stop{Already, ""}
	}
	if err := openUbuntu(r.distro); err != nil {
		return fmt.Errorf("could not open Ubuntu: %w", err)
	}
	j.Report(Waiting, -1)
	j.Logf("Choose a username and password in the Ubuntu window")
	for end := time.Now().Add(20 * time.Minute); time.Now().Before(end); {
		if err := j.sleep(userWait); err != nil {
			return err
		}
		if r.findUser() != "" {
			j.Logf("Ubuntu account: %s", r.user)
			return nil
		}
	}
	return stopf(Blocked, "No Ubuntu account yet. Open Ubuntu from the Start menu, create it, then retry")
}

// aptProgress reads the lines apt writes because of APT::Status-Fd.
var aptProgress = regexp.MustCompile(`^(dl|pm)status:[^:]*(?::[^:]*)?:([\d.]+):(.*)$`)

func (r *Real) wsl(j *Job, s catalog.Step) error {
	if err := r.needDistro(); err != nil {
		return err
	}
	user := "root"
	if !s.Root {
		if user = r.findUser(); user == "" {
			return stopf(Blocked, "Ubuntu has no user account yet")
		}
	}
	// The script runs in its own session, so that a forced stop reaches
	// everything it started inside Linux.
	const pid = "/tmp/dots-rtx-step.pid"
	script := "echo $$ > " + pid + "\nset -eo pipefail\n" + s.Script + "\n"
	shell := fmt.Sprintf("rm -f %s; f=$(mktemp) && echo %s | base64 -d > $f && setsid --wait bash -l $f < /dev/null; c=$?; rm -f $f; exit $c",
		pid, base64.StdEncoding.EncodeToString([]byte(script)))
	base := []string{"-d", r.distro, "-u", user, "--exec", "bash", "-c"}
	var said reason
	j.Report(Installing, -1)
	// A file left by another user could not be replaced.
	output("wsl.exe", "-d", r.distro, "-u", "root", "--exec", "rm", "-f", pid)
	code, _, err := run(j, command{name: "wsl.exe", args: append(base, shell),
		line: func(t string) {
			if m := aptProgress.FindStringSubmatch(t); m != nil {
				var pct float64
				fmt.Sscan(m[2], &pct)
				j.Report(Installing, pct/100)
				return
			}
			said.add(t)
			j.Logf("%s", t)
		},
		kill: func() {
			output("wsl.exe", "-d", r.distro, "-u", "root", "--exec", "bash", "-c", "kill -KILL -- -$(cat "+pid+")")
		}})
	if err != nil {
		return explainStart("WSL", err)
	}
	if code != 0 {
		return fmt.Errorf("stopped with code %d: %s", code, said)
	}
	return nil
}

// --- Docker

func (r *Real) docker(j *Job, image string) error {
	ready := func() bool {
		_, code, err := output("docker", "info", "--format", "{{.ServerVersion}}")
		return err == nil && code == 0
	}
	if !ready() {
		j.Logf("Starting Docker Desktop")
		Open(filepath.Join(os.Getenv("ProgramFiles"), "Docker", "Docker", "Docker Desktop.exe"))
		j.Report(Waiting, -1)
		j.Logf("Accept Docker's terms if its window asks")
		for end := time.Now().Add(5 * time.Minute); !ready(); {
			if time.Now().After(end) {
				return stopf(Blocked, "Docker Desktop is not running. Open it once, then retry")
			}
			if err := j.sleep(userWait); err != nil {
				return err
			}
		}
	}
	layers, last := map[string]bool{}, ""
	code, _, err := run(j, command{name: "docker", args: []string{"pull", "--platform", "linux/arm64", image}, pause: restartable,
		line: func(t string) {
			last = t
			id, what, ok := strings.Cut(t, ": ")
			if !ok || strings.Contains(id, " ") {
				j.Logf("%s", t)
				return
			}
			switch {
			case strings.HasPrefix(what, "Pulling fs layer"):
				if !layers[id] {
					layers[id] = false
				}
			case strings.HasPrefix(what, "Pull complete"), strings.HasPrefix(what, "Already exists"):
				layers[id] = true
			}
			n := 0
			for _, ok := range layers {
				if ok {
					n++
				}
			}
			if len(layers) > 0 {
				j.Report(Downloading, float64(n)/float64(len(layers)))
			}
		}})
	if err != nil {
		return explainStart("Docker", err)
	}
	if code != 0 {
		return fmt.Errorf("docker pull failed: %s", last)
	}
	return nil
}
