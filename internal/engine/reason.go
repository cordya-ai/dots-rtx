package engine

import (
	"encoding/binary"
	"os"
	"regexp"
	"strings"
	"unicode/utf16"
)

// reason picks the line that best explains why a tool stopped. Many tools go
// on with advice or the path of a log after the error itself.
type reason struct{ last, err string }

var (
	reErrorLine = regexp.MustCompile(`(?i)^(?:npm (?:error|err!) )?error\b.*\S`)
	reNpmDetail = regexp.MustCompile(`(?i)^npm (?:error|err!) (?:code|path|command|errno|syscall|a complete log)\b`)
)

func (r *reason) add(t string) {
	r.last = t
	if reErrorLine.MatchString(t) && !reNpmDetail.MatchString(t) {
		r.err = t
	}
}

func (r reason) String() string {
	if r.err != "" {
		return shorten(r.err)
	}
	return shorten(r.last)
}

func shorten(s string) string {
	const limit = 240
	if r := []rune(s); len(r) > limit {
		return strings.TrimSpace(string(r[:limit])) + "…"
	}
	return s
}

// installerReason finds in a Windows Installer log the message shown just
// before the first action that failed. It returns "" when there is none.
func installerReason(path string) string {
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return msiReason(decodeUTF16(b))
}

func msiReason(log string) string {
	said := ""
	for _, l := range strings.Split(log, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasSuffix(l, "Return value 3."):
			return shorten(said)
		case l == "", strings.HasPrefix(l, "MSI ("), strings.HasPrefix(l, "==="), strings.HasPrefix(l, "CustomAction "):
		case strings.HasPrefix(l, "Action "):
			said = "" // whatever came before belongs to an action that worked
		default:
			said = l
		}
	}
	return ""
}

func decodeUTF16(b []byte) string {
	if len(b) < 2 || b[0] != 0xff || b[1] != 0xfe {
		return string(b)
	}
	u := make([]uint16, 0, len(b)/2)
	for b = b[2:]; len(b) >= 2; b = b[2:] {
		u = append(u, binary.LittleEndian.Uint16(b))
	}
	return string(utf16.Decode(u))
}
