package engine

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// screen is a small terminal. winget only draws its progress bar on a console,
// and Windows may repaint just the characters that changed, so the text has to
// be read from the screen rather than from the byte stream.
type screen struct {
	rows     [][]rune
	x, y     int
	w, h     int
	pending  []byte
	onLine   func(string) // a line the cursor has left
	reported map[int]string
}

func newScreen(w, h int, onLine func(string)) *screen {
	return &screen{rows: make([][]rune, h), w: w, h: h, onLine: onLine, reported: map[int]string{}}
}

func (s *screen) row(y int) string { return strings.TrimSpace(string(s.rows[y])) }

// current is the text on the cursor's line.
func (s *screen) current() string { return s.row(s.y) }

func (s *screen) leave() {
	if t := s.row(s.y); t != "" && s.reported[s.y] != t {
		s.reported[s.y] = t
		s.onLine(t)
	}
}

func (s *screen) moveTo(x, y int) {
	y = max(0, min(y, s.h-1))
	if y != s.y {
		s.leave()
	}
	s.x, s.y = max(0, min(x, s.w-1)), y
}

func (s *screen) lineFeed() {
	s.leave()
	if s.y < s.h-1 {
		s.y++
		return
	}
	copy(s.rows, s.rows[1:])
	s.rows[s.h-1] = nil
	r := map[int]string{}
	for y, t := range s.reported {
		if y > 0 {
			r[y-1] = t
		}
	}
	s.reported = r
}

func (s *screen) put(r rune) {
	if s.x >= s.w {
		s.x = 0
		s.lineFeed()
	}
	for len(s.rows[s.y]) <= s.x {
		s.rows[s.y] = append(s.rows[s.y], ' ')
	}
	s.rows[s.y][s.x] = r
	s.x++
}

func (s *screen) erase(y, from, to int) {
	for x := from; x < min(to, len(s.rows[y])); x++ {
		s.rows[y][x] = ' '
	}
}

func (s *screen) Write(b []byte) {
	b = append(s.pending, b...)
	s.pending = nil
	for len(b) > 0 {
		c := b[0]
		switch {
		case c == 0x1b:
			n := s.escape(b)
			if n == 0 { // incomplete, wait for the rest
				s.pending = append([]byte(nil), b...)
				return
			}
			b = b[n:]
			continue
		case c == '\r':
			s.x = 0
		case c == '\n':
			s.lineFeed()
		case c == '\b':
			s.x = max(0, s.x-1)
		case c == '\t':
			s.x = min(s.w-1, s.x/8*8+8)
		case c < 0x20 || c == 0x7f:
		default:
			if !utf8.FullRune(b) {
				s.pending = append([]byte(nil), b...)
				return
			}
			r, n := utf8.DecodeRune(b)
			s.put(r)
			b = b[n:]
			continue
		}
		b = b[1:]
	}
}

// escape handles one escape sequence and returns its length, or 0 if b ends
// before the sequence does.
func (s *screen) escape(b []byte) int {
	if len(b) < 2 {
		return 0
	}
	switch b[1] {
	case ']', 'P', '_', '^': // strings, up to BEL or ESC \
		for i := 2; i < len(b); i++ {
			if b[i] == 7 {
				return i + 1
			}
			if b[i] == 0x1b {
				if i+1 >= len(b) {
					return 0
				}
				return i + 2
			}
		}
		return 0
	case '[':
	default:
		return 2
	}
	i := 2
	for i < len(b) && (b[i] < 0x40 || b[i] > 0x7e) {
		i++
	}
	if i == len(b) {
		return 0
	}
	args := strings.Split(string(b[2:i]), ";")
	arg := func(n, def int) int {
		if n < len(args) {
			if v, err := strconv.Atoi(args[n]); err == nil && v > 0 {
				return v
			}
		}
		return def
	}
	switch b[i] {
	case 'H', 'f':
		s.moveTo(arg(1, 1)-1, arg(0, 1)-1)
	case 'A':
		s.moveTo(s.x, s.y-arg(0, 1))
	case 'B':
		s.moveTo(s.x, s.y+arg(0, 1))
	case 'C':
		s.x = min(s.w-1, s.x+arg(0, 1))
	case 'D':
		s.x = max(0, s.x-arg(0, 1))
	case 'E':
		s.moveTo(0, s.y+arg(0, 1))
	case 'F':
		s.moveTo(0, s.y-arg(0, 1))
	case 'G':
		s.moveTo(arg(0, 1)-1, s.y)
	case 'd':
		s.moveTo(s.x, arg(0, 1)-1)
	case 'X':
		s.erase(s.y, s.x, s.x+arg(0, 1))
	case 'K':
		switch arg(0, 0) {
		case 0:
			s.erase(s.y, s.x, s.w)
		case 1:
			s.erase(s.y, 0, s.x+1)
		default:
			s.erase(s.y, 0, s.w)
		}
	case 'J':
		if arg(0, 0) == 0 {
			s.erase(s.y, s.x, s.w)
			for y := s.y + 1; y < s.h; y++ {
				s.erase(y, 0, s.w)
			}
		} else {
			for y := range s.rows {
				s.erase(y, 0, s.w)
			}
		}
	}
	return i + 1
}

var (
	reBytes   = regexp.MustCompile(`([\d.,]+) ?(B|KB|MB|GB)\s*/\s*([\d.,]+) ?(B|KB|MB|GB)`)
	rePercent = regexp.MustCompile(`(?:^|\s)(\d{1,3}) ?%`)
	reURL     = regexp.MustCompile(`https?://\S+$`)
	reLogPath = regexp.MustCompile(`(?:[A-Za-z]:\\|/)\S.*\.log$`)
	reSpinner = regexp.MustCompile(`^[-\\|/ ]*$`)
)

func toBytes(num, unit string) int64 {
	num = strings.Replace(num, ",", ".", 1)
	v, _ := strconv.ParseFloat(num, 64)
	return int64(v * map[string]float64{"B": 1, "KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30}[unit])
}

// wingetReader turns winget's screen into phases and progress. It never looks
// at words, because winget speaks the language of Windows.
type wingetReader struct {
	j     *Job
	scr   *screen
	phase Phase
	log   string // where winget says the installer's own log is
}

func newWingetReader(j *Job) *wingetReader {
	r := &wingetReader{j: j, phase: Preparing}
	r.scr = newScreen(200, 50, r.line)
	return r
}

func isProgress(t string) bool {
	return reBytes.MatchString(t) || strings.ContainsAny(t, "█▒▏▎▍▌▋▊▉") || (len(t) < 6 && rePercent.MatchString(t))
}

func (r *wingetReader) line(t string) {
	if reSpinner.MatchString(t) || isProgress(t) {
		return
	}
	r.j.Logf("%s", t)
	if m := reLogPath.FindString(t); m != "" {
		r.log = m
	}
	if reURL.MatchString(t) {
		r.phase = Downloading
		r.j.Report(Downloading, -1)
	} else if r.phase == Downloading {
		r.phase = Installing
		r.j.Report(Installing, -1)
	}
}

func (r *wingetReader) Write(b []byte) {
	r.scr.Write(b)
	t := r.scr.current()
	if !isProgress(t) {
		return
	}
	if m := reBytes.FindStringSubmatch(t); m != nil {
		r.phase = Downloading
		r.j.Bytes(toBytes(m[1], m[2]), toBytes(m[3], m[4]))
	} else if m := rePercent.FindStringSubmatch(t); m != nil {
		n, _ := strconv.Atoi(m[1])
		p := r.phase
		if p == Preparing {
			p = Installing
		}
		r.j.Report(p, float64(min(n, 100))/100)
	}
}
