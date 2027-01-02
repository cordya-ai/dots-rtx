package ui

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

var updateBanner = flag.Bool("update", false, "write the banner into docs/banner.svg")

// bannerSVG draws the home screen's banner, because Markdown has no colors
// and its fonts leave gaps between block characters.
func bannerSVG(version string) string {
	const cw, ch, left, top = 10, 20, 40, 40
	columns := len([]rune(hugeLogo[0]))
	var path strings.Builder
	for y, row := range hugeLogo {
		for x, r := range []rune(row) {
			from, h := 0, ch
			switch r {
			case ' ':
				continue
			case '▀':
				h = ch / 2
			case '▄':
				from, h = ch/2, ch/2
			}
			fmt.Fprintf(&path, "M%d %dh%dv%dh-%dz", left+x*cw, top+y*ch+from, cw, h, cw)
		}
	}
	width, right := columns*cw+2*left, left+columns*cw
	text := top + len(hugeLogo)*ch + 44
	pill := len("v"+version)*cw + 20
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="Dots RTX %s">
<defs><linearGradient id="g" gradientUnits="userSpaceOnUse" x1="%d" x2="%d" y1="0" y2="0"><stop stop-color="#4F9A00"/><stop offset="1" stop-color="#C8FF5A"/></linearGradient></defs>
<rect width="100%%" height="100%%" rx="12" fill="#0C0B16"/>
<path fill="url(#g)" d="%s"/>
<g font-family="ui-monospace,'Cascadia Mono',Consolas,Menlo,monospace" font-size="17">
<text x="%d" y="%d" fill="%s" font-weight="700" textLength="80">Dots RTX</text>
<rect x="%d" y="%d" width="%d" height="24" fill="%s"/>
<text x="%d" y="%d" fill="%s" font-weight="700" textLength="%d">v%s</text>
<text x="%d" y="%d" fill="%s" textLength="290">Your apps, native ARM64 first</text>
<text x="%d" y="%d" fill="%s" textLength="%d">%s</text>
<text x="%d" y="%d" fill="%s" textLength="%d">%s</text>
</g>
</svg>
`, width, text+30+30, version, left, right, path.String(),
		left, text, white,
		left+90, text-18, pill, green,
		left+100, text, ground, pill-20, version,
		left+90+pill+30, text, white,
		left, text+30, gray, len(Copyright)*cw, Copyright,
		left+(len(Copyright)+2)*cw, text+30, blue, len(Site)*cw, Site)
}

// README.md opens with the same banner as the app.
func TestReadmeShowsTheBanner(t *testing.T) {
	src, err := os.ReadFile("../../main.go")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`var version = "(.+)"`).FindSubmatch(src)
	if m == nil {
		t.Fatal("main.go has no version")
	}
	const file = "../../docs/banner.svg"
	want := bannerSVG(string(m[1]))
	if old, _ := os.ReadFile(file); strings.ReplaceAll(string(old), "\r\n", "\n") == want {
		return
	}
	if !*updateBanner {
		t.Fatal("the banner is out of date. Run: go test ./internal/ui -update")
	}
	if err := os.WriteFile(file, []byte(want), 0o644); err != nil {
		t.Fatal(err)
	}
}
