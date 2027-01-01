//go:build !windows

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
)

// The output of real failures on an ARM64 computer.
func TestReason(t *testing.T) {
	for want, lines := range map[string][]string{
		"npm error Error installing gws: Unsupported platform: aarch64-pc-windows-msvc": {"npm error code 1", "npm error path C:\\x",
			"npm error command failed", "npm error Error installing gws: Unsupported platform: aarch64-pc-windows-msvc",
			"npm error Supported platforms: x86_64-pc-windows-msvc", "npm error A complete log of this run can be found in: C:\\x.log"},
		"error: failed to compile `steamguard-cli v0.19.0`": {"error: failed to run custom build command for `ring v0.17.14`", "--- stderr",
			"error: failed to compile `steamguard-cli v0.19.0`", "To reuse those artifacts with a future compilation, set the environment variable"},
		"error: Failed to install entrypoints for `langflow`": {"error: Failed to install entrypoints for `langflow`", "Did you mean `uv tool install langflow-base`?"},
		"but was required as: x":                              {"go: version constraints conflict:", "but was required as: x"},
	} {
		var r reason
		for _, l := range lines {
			r.add(l)
		}
		if r.String() != want {
			t.Errorf("got %q, want %q", r, want)
		}
	}
}

const msiLog = "=== Logging started: 1/1/2027  11:24:26 ===\r\nAction start 11:24:26: INSTALL.\r\nAction start 11:24:26: LaunchConditions.\r\n" +
	"MSI (s) (C8:34) [11:24:26:674]: Product: calibre 64bit -- This installer is for x64 computers.\r\n\r\n" +
	"This installer is for x64 computers.\r\nAction ended 11:24:26: LaunchConditions. Return value 3.\r\n" +
	"Action ended 11:24:26: INSTALL. Return value 3.\r\nProperty(S): X = 1\r\n"

func TestInstallerFailureIsExplained(t *testing.T) {
	log := filepath.Join(t.TempDir(), "My App.1.0.log")
	b := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(msiLog)) {
		b = append(b, byte(u), byte(u>>8))
	}
	if err := os.WriteFile(log, b, 0o644); err != nil {
		t.Fatal(err)
	}
	fakes(t, map[string]string{"winget": "printf 'O log do instalador esta em: " + log + "\\r\\n'; exit 73"})
	s := until(t, start(t, t.TempDir(), item("a", catalog.Native, nil, wg("A"))), "end", finished)
	if s.Items[0].Status != Failed || !strings.Contains(s.Items[0].Detail, "This installer is for x64 computers.") {
		t.Fatalf("%+v", s.Items[0])
	}
	if got := msiReason("Action start 1: A.\nnoise\nAction ended 1: A. Return value 1.\nAction ended 1: B. Return value 3."); got != "" {
		t.Errorf("blamed %q", got)
	}
}

func TestWingetLeavesANewerCopyAlone(t *testing.T) {
	d := fakes(t, map[string]string{"winget": "touch $D/ran; exit 73"})
	t.Setenv("APPS", d)
	os.MkdirAll(d+"/Copilot/160/Installer", 0o755)
	it := item("a", catalog.Native, nil, wg("A"))
	it.Detect = &catalog.Detect{Type: "path", Values: []string{"%APPS%/Copilot/*/Installer"}}
	s := until(t, start(t, t.TempDir(), it), "end", finished)
	if _, err := os.Stat(d + "/ran"); err == nil || s.Items[0].Status != Already {
		t.Fatalf("%+v", s.Items[0])
	}
}
