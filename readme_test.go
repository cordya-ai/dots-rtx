package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

var update = flag.Bool("update", false, "write the application list into README.md")

func applications(c *catalog.Catalog) string {
	var b strings.Builder
	count := map[catalog.Arch]int{}
	place := map[string]int{}
	for _, it := range c.Items {
		count[it.Arch]++
		place[it.Target]++
	}
	fmt.Fprintf(&b, "%d entries: %d for Windows and %d for Ubuntu.\n\n", len(c.Items), place["windows"], place["wsl"])
	b.WriteString("| Status | Meaning | Entries |\n| --- | --- | ---: |\n")
	fmt.Fprintf(&b, "| ✅ Native ARM64 | Built for ARM64. Runs at full speed. Installed first | %d |\n", count[catalog.Native])
	fmt.Fprintf(&b, "| 🟡 Emulated | Built for Intel or AMD. Windows translates it, so it can be slower. Installed second | %d |\n", count[catalog.Emulated])
	fmt.Fprintf(&b, "| ⚪ Not verified | Nobody has confirmed how it runs on ARM64. Installed last | %d |\n\n", count[catalog.Unverified])
	b.WriteString("**Recommended** means selected at first. **By hand** means Dots RTX opens the\npage and you finish it.\n")
	mark := map[catalog.Arch]string{catalog.Native: "✅ Native ARM64", catalog.Emulated: "🟡 Emulated", catalog.Unverified: "⚪ Not verified"}
	for _, g := range c.Groups {
		fmt.Fprintf(&b, "\n### %s\n\n| Application | Status | Runs in | Recommended | By hand |\n| --- | --- | --- | :---: | :---: |\n", g)
		for _, it := range c.Items {
			if it.Group != g {
				continue
			}
			where, rec, hand := "Windows", "", ""
			if it.Target == "wsl" {
				where = "Ubuntu"
			}
			if it.Default {
				rec = "Yes"
			}
			if it.Manual() {
				hand = "Yes"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", strings.ReplaceAll(it.Name, "|", `\|`), mark[it.Arch], where, rec, hand)
		}
	}
	return b.String()
}

// The list in README.md must match the catalog.
func TestReadmeListsEveryApplication(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	const start, end = "<!-- applications:start -->\n", "<!-- applications:end -->"
	raw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	head, rest, ok := strings.Cut(string(raw), start)
	old, tail, ok2 := strings.Cut(rest, end)
	if !ok || !ok2 {
		t.Fatal("README.md lost its markers")
	}
	want := "\n" + applications(c) + "\n"
	if old == want {
		return
	}
	if !*update {
		t.Fatal("the application list is out of date. Run: go test . -update")
	}
	if err := os.WriteFile("README.md", []byte(head+start+want+end+tail), 0o644); err != nil {
		t.Fatal(err)
	}
}
