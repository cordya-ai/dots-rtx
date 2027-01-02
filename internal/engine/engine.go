// Package engine runs an install plan one item at a time and lets the caller
// pause, resume and cancel it.
package engine

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/plan"
)

type Status string

const (
	Pending  Status = "pending"
	Running  Status = "running"
	Done     Status = "done"
	Already  Status = "already"  // it was there before
	Failed   Status = "failed"   // it ran and did not work
	Blocked  Status = "blocked"  // it could not run
	NeedsYou Status = "needsyou" // the user has to finish it by hand
	Restart  Status = "restart"  // Windows must restart before it can go on
	Canceled Status = "canceled"
)

// OK reports whether other items may build on this one.
func (s Status) OK() bool { return s == Done || s == Already }

type Phase string

const (
	Preparing   Phase = "Preparing"
	Downloading Phase = "Downloading"
	Installing  Phase = "Installing"
	Waiting     Phase = "Waiting for you"
)

// stop is an error that sets the item's status.
type stop struct {
	status Status
	msg    string
}

func (s *stop) Error() string { return s.msg }

func stopf(st Status, format string, a ...any) error {
	return &stop{st, fmt.Sprintf(format, a...)}
}

type ItemState struct {
	Item   *catalog.Item
	Added  bool
	Status Status
	Detail string

	Phase       Phase
	Frac        float64 // 0..1, or -1 when the installer does not say
	Cur, Total  int64   // bytes, while downloading
	Speed       float64 // bytes per second
	Started     time.Time
	Ended       time.Time
	WantsReboot bool
}

// Snapshot is a copy of everything the interface shows.
type Snapshot struct {
	Remove      bool
	Update      bool
	Items       []ItemState
	Manual      []*catalog.Item
	Current     int // -1 when nothing runs
	Paused      bool
	Holding     bool // paused and standing still
	Canceling   bool
	AskContinue bool // native items wait for a restart; continue with emulated?
	Finished    bool
	Log         []string // what the log level lets through
	LogLevel    Level
	Started     time.Time
	Ended       time.Time
}

// Progress reports how far a scan is: parts done out of total, and the
// names of the parts still being looked at.
type Progress func(done, total int, left []string)

// ScanLabels names the parts of a scan for people.
var ScanLabels = map[string]string{
	"winget": "winget", "ubuntu": "Ubuntu", "windows": "Windows programs", "pip": "Python packages",
	"uv": "uv tools", "cargo": "Cargo", "gem": "Ruby gems", "vscode": "VS Code extensions",
	"docker": "Docker images", "github": "GitHub releases", "npm": "npm packages", "driver": "NVIDIA driver",
}

func scanLabel(t string) string {
	if l, ok := ScanLabels[t]; ok {
		return l
	}
	return t
}

// Backend carries out one step.
type Backend interface {
	Step(j *Job, s catalog.Step) error
	Elevated() bool
	// Scan returns the installed items with their version, which is empty
	// when unknown, and what it could not look at. It calls progress, if
	// set, each time one part of the computer has been looked at.
	Scan(c *catalog.Catalog, progress Progress) (installed map[string]string, problems []string)
	// Updates returns the newer version of each installed item that has
	// one, and what it could not look at. installed comes from Scan.
	Updates(c *catalog.Catalog, installed map[string]string, progress Progress) (newer map[string]string, problems []string)
}

type Engine struct {
	ctl     *control
	backend Backend
	store   *Store
	log     *logFile
	remove  bool
	update  bool

	mu          sync.Mutex
	items       []*ItemState
	manual      []*catalog.Item
	index       map[string]int
	current     int
	lines       []logLine
	held        []string // routine output the log level leaves out
	level       Level
	ask, answer bool
	finished    bool
	started     time.Time
	ended       time.Time
}

// New prepares a run. Results already recorded in store are kept.
func New(p *plan.Plan, b Backend, store *Store) *Engine {
	e := &Engine{ctl: newControl(), backend: b, store: store, remove: p.Remove, update: p.Update, manual: p.Manual, index: map[string]int{}, current: -1}
	for i, en := range p.Entries {
		st := &ItemState{Item: en.Item, Added: en.Added, Status: Pending, Frac: -1}
		if r, ok := store.Result(en.Item.ID); ok && (r.Status.OK() || r.Status == NeedsYou) {
			st.Status, st.Detail, st.WantsReboot = r.Status, r.Detail, r.WantsReboot
		}
		e.items = append(e.items, st)
		e.index[en.Item.ID] = i
	}
	e.log = openLog(store.Dir())
	return e
}

func (e *Engine) LogPath() string { return e.log.path }

// Start runs the plan in the background.
func (e *Engine) Start() {
	e.mu.Lock()
	e.finished, e.ask, e.answer = false, false, false
	e.started, e.ended = time.Now(), time.Time{}
	level := e.level
	e.mu.Unlock()
	e.log.write(LogFull, "Dots RTX log, level: "+level.String())
	go e.run()
}

// Retry queues everything that did not succeed and runs again.
func (e *Engine) Retry() {
	e.mu.Lock()
	for _, it := range e.items {
		if !it.Status.OK() {
			*it = ItemState{Item: it.Item, Added: it.Added, Status: Pending, Frac: -1}
		}
	}
	e.mu.Unlock()
	e.ctl.update(func(s *signals) { *s = signals{} })
	e.Start()
}

func (e *Engine) Pause()  { e.ctl.update(func(s *signals) { s.paused = true }) }
func (e *Engine) Resume() { e.ctl.update(func(s *signals) { s.paused = false }) }

// Cancel stops after the current item, or during it if it is only
// downloading. With force the current installer is killed.
func (e *Engine) Cancel(force bool) {
	e.ctl.update(func(s *signals) { s.cancel = true; s.force = s.force || force })
}

// Continue goes on to the emulated items although some native ones still
// wait for a restart.
func (e *Engine) Continue() {
	e.mu.Lock()
	e.answer = true
	e.mu.Unlock()
	e.ctl.update(nil)
}

func (e *Engine) Snapshot() Snapshot {
	sig := e.ctl.get()
	e.ctl.mu.Lock()
	holding := e.ctl.holding
	e.ctl.mu.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()
	s := Snapshot{Remove: e.remove, Update: e.update, Manual: e.manual, Current: e.current, Paused: sig.paused, Holding: holding, Canceling: sig.cancel,
		AskContinue: e.ask, Finished: e.finished, Started: e.started, Ended: e.ended}
	for _, it := range e.items {
		s.Items = append(s.Items, *it)
	}
	s.LogLevel = e.level
	for _, l := range e.lines {
		if l.level >= e.level {
			s.Log = append(s.Log, l.text)
		}
	}
	return s
}

func (e *Engine) finish(i int, st Status, detail string) {
	e.mu.Lock()
	it := e.items[i]
	it.Status, it.Detail, it.Ended, it.Phase = st, detail, time.Now(), ""
	r := Result{Status: st, Detail: detail, WantsReboot: it.WantsReboot}
	id, name := it.Item.ID, it.Item.Name
	e.mu.Unlock()
	if err := e.store.Set(id, r); err != nil {
		e.errorf("Could not save progress: %v", err)
	}
	text := fmt.Sprintf("%s: %s", name, st)
	if detail != "" {
		text += " (" + detail + ")"
	}
	switch st {
	case Failed:
		e.errorf("%s", text)
		e.explain()
	case Blocked, NeedsYou, Restart:
		e.warnf("%s", text)
	default:
		e.logf("%s", text)
	}
	if r.WantsReboot && st.OK() {
		e.warnf("%s: restart Windows to finish", name)
	}
}

func (e *Engine) run() {
	defer keepAwake()()
	canceled := false
	for i := range e.items {
		e.mu.Lock()
		it := *e.items[i]
		e.mu.Unlock()
		if it.Status != Pending {
			continue
		}
		if !canceled && !e.remove && i > 0 && it.Item.Arch != catalog.Native {
			canceled = e.waitForRestartChoice() != nil
		}
		if !canceled {
			canceled = e.ctl.gate() != nil
		}
		if canceled {
			e.finish(i, Canceled, "")
			continue
		}
		if st, why := e.obstacle(it.Item); st != "" {
			e.finish(i, st, why)
			continue
		}
		canceled = e.runItem(i)
	}
	e.mu.Lock()
	e.current, e.finished, e.ended = -1, true, time.Now()
	complete := true
	for _, it := range e.items {
		if !it.Status.OK() && it.Status != NeedsYou {
			complete = false
		}
	}
	e.mu.Unlock()
	if complete {
		e.store.Clear()
	}
}

// waitForRestartChoice keeps "native first" true: when native items cannot go
// on without a restart, the emulated ones wait until the user decides.
func (e *Engine) waitForRestartChoice() error {
	for {
		e.mu.Lock()
		waiting := false
		for _, it := range e.items {
			waiting = waiting || (it.Item.Arch == catalog.Native && it.Status == Restart)
		}
		e.ask = waiting && !e.answer
		ask := e.ask
		e.mu.Unlock()
		if !ask {
			return nil
		}
		s := e.ctl.get()
		e.mu.Lock()
		answered := e.answer
		e.mu.Unlock()
		if s.cancel {
			e.mu.Lock()
			e.ask = false
			e.mu.Unlock()
			return ErrCanceled
		}
		if !answered {
			<-s.changed
		}
	}
}

func (e *Engine) obstacle(it *catalog.Item) (Status, string) {
	if e.remove {
		return "", ""
	}
	for _, id := range it.Needs {
		if e.update {
			break // what it needs is there, even if that did not update
		}
		i, ok := e.index[id]
		if !ok {
			continue // a page to open by hand; cannot be checked
		}
		e.mu.Lock()
		dep := *e.items[i]
		e.mu.Unlock()
		if dep.Status == Restart {
			return Restart, "Waits for " + dep.Item.Name
		}
		if !dep.Status.OK() {
			return Blocked, fmt.Sprintf("Needs %s, which is not installed", dep.Item.Name)
		}
	}
	if it.Admin == "required" && !e.backend.Elevated() {
		return Blocked, "Needs administrator rights. Reopen this app as administrator"
	}
	if it.Admin == "forbidden" && e.backend.Elevated() {
		return Blocked, "Its installer refuses administrator mode. Reopen this app normally, then retry"
	}
	return "", ""
}

func (e *Engine) runItem(i int) (canceled bool) {
	e.mu.Lock()
	it := e.items[i]
	it.Status, it.Started, it.Phase, it.Frac = Running, time.Now(), Preparing, -1
	e.current, e.held = i, nil
	item := it.Item
	e.mu.Unlock()
	steps := item.Steps
	switch {
	case e.remove:
		steps = item.Remove
		e.logf("== Removing %s", item.Name)
	case e.update:
		steps = item.UpdateSteps()
		e.logf("== Updating %s", item.Name)
	default:
		e.logf("== %s (%s)", item.Name, item.Arch.Label())
	}

	j := &Job{e: e, i: i, Item: item, Remove: e.remove, Update: e.update, control: e.ctl}
	var err error
	already := true
	for _, s := range steps {
		if err = e.ctl.gate(); err != nil {
			break
		}
		j.Report(Preparing, -1)
		err = e.backend.Step(j, s)
		var st *stop
		if errors.As(err, &st) && st.status == Already {
			err = nil
			continue
		}
		already = false
		if err != nil {
			break
		}
	}
	var st *stop
	switch {
	case err == nil && already:
		e.finish(i, Already, "")
	case err == nil:
		e.finish(i, Done, "")
	case errors.Is(err, ErrCanceled):
		e.finish(i, Canceled, "")
		return true
	case errors.As(err, &st):
		e.finish(i, st.status, st.msg)
	default:
		e.finish(i, Failed, err.Error())
	}
	return false
}

// Job is what a backend uses to report on the item it is working on.
type Job struct {
	*control
	e      *Engine
	i      int
	Item   *catalog.Item
	Remove bool
	Update bool

	last      time.Time
	lastBytes int64
}

func (j *Job) Logf(format string, a ...any)  { j.e.logf("   "+format, a...) }
func (j *Job) Warnf(format string, a ...any) { j.e.warnf(j.Item.Name+": "+format, a...) }

// Report sets the phase and, when known, how far along it is.
func (j *Job) Report(p Phase, frac float64) {
	j.e.mu.Lock()
	it := j.e.items[j.i]
	changed := it.Phase != p
	it.Phase, it.Frac = p, frac
	it.Cur, it.Total, it.Speed = 0, 0, 0
	j.e.mu.Unlock()
	if changed {
		j.update(nil) // whoever supervises the process looks at the phase again
	}
}

// Bytes reports download progress.
func (j *Job) Bytes(cur, total int64) {
	j.e.mu.Lock()
	it := j.e.items[j.i]
	changed := it.Phase != Downloading
	it.Phase, it.Cur, it.Total, it.Frac = Downloading, cur, total, -1
	if total > 0 {
		it.Frac = min(1, float64(cur)/float64(total))
	}
	now := time.Now()
	if changed || cur < j.lastBytes || j.last.IsZero() {
		j.last, j.lastBytes, it.Speed = now, cur, 0
	} else if d := now.Sub(j.last).Seconds(); d >= 0.5 {
		v := float64(cur-j.lastBytes) / d
		if it.Speed > 0 {
			v = it.Speed*0.7 + v*0.3
		}
		it.Speed, j.last, j.lastBytes = v, now, cur
	}
	j.e.mu.Unlock()
	if changed {
		j.update(nil)
	}
}

func (j *Job) phase() Phase {
	j.e.mu.Lock()
	defer j.e.mu.Unlock()
	return j.e.items[j.i].Phase
}

// WantReboot marks an install that worked but finishes after a restart.
func (j *Job) WantReboot() {
	j.e.mu.Lock()
	j.e.items[j.i].WantsReboot = true
	j.e.mu.Unlock()
}
