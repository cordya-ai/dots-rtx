package engine

import (
	"bufio"
	"bytes"
	"io"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// process is a running program, with the platform parts filled in.
type process interface {
	io.Reader // output, both streams together
	Wait() (int, error)
	Suspend()
	Resume()
	Kill() // the program and everything it started
}

type pauseMode int

const (
	finishFirst pauseMode = iota // it changes the system: let it end, then pause
	suspendDL                    // freeze it while it downloads
	restartable                  // stop it and start it again later
)

type command struct {
	name  string
	args  []string
	raw   string // the whole command line as Windows stores it, instead of args
	pty   bool
	cols  int // width of the console, 200 if not set
	pause pauseMode
	sink  io.Writer // raw output; nil means log each line through onLine
	line  func(string)
	kill  func() // extra clean-up when the user forces a stop
}

func (c command) width() int {
	if c.cols == 0 {
		return 200
	}
	return c.cols
}

type sinkFunc func([]byte)

func (f sinkFunc) Write(b []byte) (int, error) { f(b); return len(b), nil }

// run starts a program, follows it, and applies pause and cancel to it.
// frozen reports whether it was suspended at some point.
func run(j *Job, c command) (code int, frozen bool, err error) {
	for {
		again := false
		code, frozen, again, err = runOnce(j, c)
		if !again {
			return
		}
		if err = j.gate(); err != nil {
			return
		}
	}
}

func runOnce(j *Job, c command) (code int, frozen, again bool, err error) {
	if err = j.gate(); err != nil {
		return
	}
	p, err := startProcess(c)
	if err != nil {
		return
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if c.sink != nil {
			io.Copy(c.sink, p)
			return
		}
		readLines(p, c.line)
	}()
	var werr error
	go func() {
		code, werr = p.Wait()
		// An application that the installer opened may keep the pipe open.
		read := make(chan struct{})
		go func() { wg.Wait(); close(read) }()
		select {
		case <-read:
		case <-time.After(3 * time.Second):
		}
		close(done)
	}()

	suspended, killed := false, false
	for {
		s := j.get()
		safe := c.pause == restartable || (c.pause == suspendDL && j.phase() == Downloading)
		switch {
		case killed:
		case s.force || (s.cancel && (safe || suspended)):
			if c.kill != nil {
				c.kill()
			}
			p.Kill()
			killed = true
		case s.paused && c.pause == restartable:
			p.Kill()
			killed, again = true, true
		case s.paused && safe && !suspended:
			p.Suspend()
			suspended, frozen = true, true
			j.hold(true)
		case !s.paused && suspended:
			p.Resume()
			suspended = false
			j.hold(false)
		}
		select {
		case <-done:
			j.hold(false)
			if killed && !again {
				err = ErrCanceled
			} else if !again {
				err = werr
			}
			return
		case <-s.changed:
		}
	}
}

// readLines splits on \n and \r, and copes with the UTF-16 that some Windows
// tools print.
func readLines(r io.Reader, f func(string)) {
	if f == nil {
		f = func(string) {}
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	sc.Split(func(d []byte, eof bool) (int, []byte, error) {
		if i := bytes.IndexAny(d, "\r\n"); i >= 0 {
			return i + 1, d[:i], nil
		}
		if eof && len(d) > 0 {
			return len(d), d, nil
		}
		return 0, nil, nil
	})
	for sc.Scan() {
		if t := cleanLine(sc.Bytes()); t != "" {
			f(t)
		}
	}
	io.Copy(io.Discard, r)
}

func cleanLine(b []byte) string {
	b = bytes.ReplaceAll(b, []byte{0}, nil)
	var out string
	s := newScreen(4000, 2, func(string) {})
	if !utf8.Valid(b) {
		b = []byte(strings.ToValidUTF8(string(b), "?"))
	}
	s.Write(b)
	out = s.current()
	return out
}

// output runs a short command and returns what it printed.
func output(name string, args ...string) (string, int, error) {
	p, err := startProcess(command{name: name, args: args})
	if err != nil {
		return "", -1, err
	}
	var sb strings.Builder
	got := make(chan struct{})
	go func() {
		readLines(p, func(t string) { sb.WriteString(t + "\n") })
		close(got)
	}()
	t := time.AfterFunc(2*time.Minute, p.Kill)
	defer t.Stop()
	code, err := p.Wait()
	select {
	case <-got:
	case <-time.After(3 * time.Second):
		return "", code, err
	}
	return strings.TrimSpace(sb.String()), code, err
}
