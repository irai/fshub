package app

import (
	"fmt"
	"runtime"

	"github.com/irai/fshub/msfs/bridge/install"
)

// installBridge puts the fshub bridge into the MSFS 2024 Community folder
// (EFB flight plan sync), so nobody has to copy files. It runs once at
// startup, usually before the sim, which loads Community packages only when
// it starts. The result shows on the cockpit page; an install also goes to
// the console, since the log shows errors only by default.
func (a *App) installBridge() {
	if a.Opts.NoSim || runtime.GOOS != "windows" {
		return
	}
	res, errs := install.Ensure()
	var notes []string
	for _, r := range res {
		switch r.Action {
		case install.Installed, install.Updated:
			fmt.Println("fshub: " + r.Message())
			notes = append(notes, r.Message())
		case install.Skipped:
			a.Opts.Logger.Warn("fshub: bridge not installed", "reason", r.Message())
			notes = append(notes, r.Message())
		}
	}
	for _, err := range errs {
		a.Opts.Logger.Error("fshub: installing the bridge", "error", err)
		notes = append(notes, "Could not install the fshub bridge: "+err.Error())
	}
	a.bridgeMu.Lock()
	a.bridgeNotes = notes
	a.bridgeMu.Unlock()
}

// BridgeNotes are the startup bridge install messages for the cockpit page.
func (a *App) BridgeNotes() []string {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	return append([]string(nil), a.bridgeNotes...)
}
