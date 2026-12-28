// Command apish is a terminal API client.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
	"github.com/PsydoV2/Apish/internal/tui"
)

// version is set by GoReleaser.
var version = ""

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("apish", buildVersion())
		return
	}

	state, err := config.LoadState()
	p := tea.NewProgram(tui.New(state, err, buildVersion()), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to run apish: %v\n", err)
		os.Exit(1)
	}
}

// buildVersion falls back to the module version, which "go install" provides.
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
