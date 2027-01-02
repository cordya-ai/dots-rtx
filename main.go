// Dots RTX installs, updates and uninstalls applications on an RTX Spark ProArt P16,
// in Windows and in Ubuntu under WSL 2, native ARM64 first.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evandroreis-cordya/dots-rtx/internal/catalog"
	"github.com/evandroreis-cordya/dots-rtx/internal/engine"
	"github.com/evandroreis-cordya/dots-rtx/internal/plan"
	"github.com/evandroreis-cordya/dots-rtx/internal/ui"
)

var version = "1.4.0"

func main() {
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, "dots-rtx:", err)
		os.Exit(1)
	}
}

func start() error {
	showVersion := flag.Bool("version", false, "print the version")
	list := flag.Bool("list", false, "print the catalog")
	showPlan := flag.Bool("plan", false, "print what the recommended selection installs, in order")
	simulate := flag.Bool("simulate", false, "try the interface; nothing is installed, updated or removed")
	logLevel := flag.String("log-level", "", "full, warning or errors, for this session; without it the app uses the level you chose last")
	config := flag.String("config", "", "the list of applications to use; without it, apps.json in the Dots RTX data folder (a fresh copy when simulating)")
	flag.Parse()

	if *showVersion {
		fmt.Println("Dots RTX", version)
		return nil
	}
	var level engine.Level
	if *logLevel != "" {
		var err error
		if level, err = engine.ParseLevel(*logLevel); err != nil {
			return err
		}
	}
	var err error
	dir := engine.DataDir()
	if *simulate {
		if dir, err = os.MkdirTemp("", "dots-rtx-simulation"); err != nil {
			return err
		}
		defer os.RemoveAll(dir)
	}
	path := *config
	if path == "" {
		path = filepath.Join(dir, catalog.FileName)
	}
	c, problems, err := catalog.ReadFile(path)
	if *list || *showPlan {
		if err == nil && len(problems) > 0 {
			err = fmt.Errorf("%s", problems[0])
		}
		if err != nil {
			return fmt.Errorf("%s: %w. Open Dots RTX to fix it", path, err)
		}
	}
	if *list {
		for _, it := range c.Items {
			fmt.Printf("%-10s  %-7s  %-34s  %s\n", it.Arch, it.Target, it.ID, it.Name)
		}
		return nil
	}
	if *showPlan {
		sel := map[string]bool{}
		for _, it := range c.Items {
			sel[it.ID] = it.Default
		}
		p, err := plan.Build(c, sel, nil)
		if err != nil {
			return err
		}
		for i, e := range p.Entries {
			fmt.Printf("%3d  %-10s  %-7s  %s\n", i+1, e.Item.Arch, e.Item.Target, e.Item.Name)
		}
		for _, it := range p.Manual {
			fmt.Printf("     by hand              %s\n", it.Name)
		}
		return nil
	}

	var b engine.Backend
	if *simulate {
		b = engine.NewSimulated(40*time.Millisecond, "nvidia-driver", "git", "powershell", "wsl", "wsl-user", "wsl-base", "vscode", "rustup", "procs", "vs-buildtools", "llama-cpp", "steam")
	} else {
		if runtime.GOOS != "windows" {
			return fmt.Errorf("it installs applications on Windows only. Use --simulate to try the interface here")
		}
		b = engine.NewReal(dir)
	}
	if *logLevel == "" {
		level = engine.LoadLevel(dir)
	}
	m := ui.New(version, c, b, dir, *simulate, level)
	m.UseFile(path, problems, err)
	_, err = tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}
