package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Level says how much goes into the log.
type Level int

const (
	LogFull    Level = iota // everything, with all output of the installers
	LogWarning              // warnings and errors
	LogErrors               // errors only
)

var levelNames = []string{"full", "warning", "errors"}

func (l Level) String() string { return levelNames[l] }

// Next goes round the levels.
func (l Level) Next() Level { return (l + 1) % Level(len(levelNames)) }

func ParseLevel(s string) (Level, error) {
	for i, n := range levelNames {
		if strings.EqualFold(s, n) {
			return Level(i), nil
		}
	}
	return LogFull, fmt.Errorf("unknown log level %q. Use full, warning or errors", s)
}

type settings struct {
	LogLevel string `json:"logLevel"`
}

// LoadLevel returns the saved level, or full.
func LoadLevel(dir string) Level {
	var s settings
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		json.Unmarshal(b, &s)
	}
	l, _ := ParseLevel(s.LogLevel)
	return l
}

func SaveLevel(dir string, l Level) error {
	b, err := json.Marshal(settings{LogLevel: l.String()})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "settings.json"), b, 0o644)
}

type logLine struct {
	level Level // the strictest setting that still shows it
	text  string
}

type logFile struct {
	mu   sync.Mutex
	f    *os.File
	path string
}

func openLog(dir string) *logFile {
	if dir == "" {
		return &logFile{}
	}
	d := filepath.Join(dir, "logs")
	os.MkdirAll(d, 0o755)
	p := filepath.Join(d, "run-"+time.Now().Format("20060102-150405")+".log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return &logFile{}
	}
	return &logFile{f: f, path: p}
}

func (l *logFile) write(level Level, s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		mark := map[Level]string{LogWarning: "WARNING ", LogErrors: "ERROR "}[level]
		fmt.Fprintf(l.f, "%s %s%s\n", time.Now().Format("15:04:05"), mark, s)
	}
}

// SetLogLevel applies from the next line on.
func (e *Engine) SetLogLevel(l Level) {
	e.mu.Lock()
	changed := e.level != l
	e.level = l
	running := !e.started.IsZero()
	e.mu.Unlock()
	if changed && running {
		e.log.write(LogFull, "Log level is now "+l.String())
	}
}

func (e *Engine) logf(format string, a ...any)   { e.add(LogFull, format, a...) }
func (e *Engine) warnf(format string, a ...any)  { e.add(LogWarning, format, a...) }
func (e *Engine) errorf(format string, a ...any) { e.add(LogErrors, format, a...) }

const tailLines = 15

func (e *Engine) add(level Level, format string, a ...any) {
	line := strings.TrimRight(fmt.Sprintf(format, a...), " \r\n")
	if line == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if level >= e.level {
		e.log.write(level, line)
	} else {
		// Kept back in case the item fails: the reason is in its output.
		e.held = append(e.held, line)
		e.held = e.held[max(0, len(e.held)-tailLines):]
	}
	e.lines = append(e.lines, logLine{level, line})
	keep := 0
	for i := len(e.lines) - 1; i >= 0; i-- { // drop routine lines before others
		if e.lines[i].level == LogFull {
			keep++
		}
		if keep > 200 || len(e.lines)-i > 1000 {
			e.lines = append(e.lines[:i:i], e.lines[i+1:]...)
			break
		}
	}
}

// explain writes the output that a stricter level left out, once an item has
// failed.
func (e *Engine) explain() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.held) > 0 {
		e.log.write(LogErrors, "Last output before the error:")
		for _, l := range e.held {
			e.log.write(LogErrors, l)
		}
	}
	e.held = nil
}
