//go:build !windows

package engine

// This file lets the app and its tests run on Linux or macOS. Real installs
// happen only on Windows.

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/creack/pty"
)

type unixProc struct {
	pid  int
	r    io.Reader
	wait func() (int, error)
}

func (p *unixProc) Read(b []byte) (int, error) { return p.r.Read(b) }
func (p *unixProc) Wait() (int, error)         { return p.wait() }
func (p *unixProc) Suspend()                   { syscall.Kill(-p.pid, syscall.SIGSTOP) }
func (p *unixProc) Resume()                    { syscall.Kill(-p.pid, syscall.SIGCONT) }
func (p *unixProc) Kill()                      { syscall.Kill(-p.pid, syscall.SIGKILL) }

func startProcess(c command) (process, error) {
	if c.raw != "" {
		c.name, c.args = "sh", []string{"-c", c.raw}
	}
	cmd := exec.Command(c.name, c.args...)
	if c.pty {
		f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 50, Cols: uint16(c.width())})
		if err != nil {
			return nil, err
		}
		return &unixProc{pid: cmd.Process.Pid, r: f, wait: func() (int, error) { return exitCode(cmd.Wait()) }}, nil
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return startPiped(cmd, func(p *os.Process, r io.Reader, wait func() (int, error)) process {
		return &unixProc{pid: p.Pid, r: r, wait: wait}
	})
}

func refreshPath()            {}
func Elevated() bool          { return true }
func RelaunchElevated() error { return nil }
func Open(url string) error   { return nil }
func openUbuntu(string) error { return nil }
func FreeSpace() uint64       { return 1 << 40 }
func DataDir() string {
	d, _ := os.UserCacheDir()
	return filepath.Join(d, "DotsRTX")
}

var uninstallList = func() []uninstallEntry { return nil }

func keepAwake() func() { return func() {} }
