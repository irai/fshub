package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/gns/navdb"
)

// The Import button of the VFR waypoints, on the Data page. The user chooses a
// CSV file, and fshub keeps the waypoints in its own folder (vfrFile), so the
// file chosen can be moved or deleted. The file goes to the host the button
// is pressed on, and no other: its terms are not known.

// setVFRImport is the button's setting id, on the Data page.
const setVFRImport = "vfr:import"

// vfrImport is this host's import.
type vfrImport struct {
	busy sync.Mutex // held while the user is asked for a file
	once sync.Once
	done chan struct{} // a new file: watchVFRFile loads it
	// pick asks the user for a file, "" when they cancel. nil for the
	// desktop's file dialog; tests set it.
	pick func() (string, error)
}

// ready returns the channel that says a file was imported.
func (v *vfrImport) ready() chan struct{} {
	v.once.Do(func() { v.done = make(chan struct{}, 1) })
	return v.done
}

// canImportVFR reports whether this host can ask the user for a file.
func (a *App) canImportVFR() bool {
	return a.vfrGet.pick != nil || a.windowsOK() && display.CanPickFile()
}

// pressVFRImport is the button: it asks for a file and imports it. It returns
// what to tell the user, "" when they cancelled.
func (a *App) pressVFRImport() (string, error) {
	if !a.canImportVFR() {
		return "", errors.New("this host can't show a file dialog: put the file at " + a.vfrFile())
	}
	v := &a.vfrGet
	if !v.busy.TryLock() {
		return "", nil // pressed twice: the dialog is open
	}
	defer v.busy.Unlock()
	pick := v.pick
	if pick == nil {
		pick = func() (string, error) {
			a.sys.mu.Lock()
			win := a.sys.win
			a.sys.mu.Unlock()
			return display.PickFile(win, "Import VFR waypoints", "CSV files", "*.csv")
		}
	}
	path, err := pick()
	if err != nil || path == "" {
		return "", err
	}
	n, skipped, err := a.importVFR(path)
	if err != nil {
		a.Opts.Logger.Error("fshub: importing VFR waypoints", "file", path, "error", err)
		return "", err
	}
	a.Opts.Logger.Info("fshub: VFR waypoints imported", "file", path, "waypoints", n, "skipped", skipped)
	said := thousands(n) + " VFR waypoints imported"
	if skipped > 0 {
		said += fmt.Sprintf(". Lines left out, with no code or position: %s", thousands(skipped))
	}
	return said, nil
}

// importVFR takes the waypoints of the file at path in place of the ones this
// host has. A file that is no good leaves those as they are.
func (a *App) importVFR(path string) (n, skipped int, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, fmt.Errorf("can't read the file: %w", err)
	}
	to := a.vfrFile()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return 0, 0, err
	}
	// What is checked is what is kept, and it takes the old file's place in
	// one step, so the panels never load half a file.
	tmp := to + ".new"
	defer os.Remove(tmp) // gone already when all is well
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return 0, 0, err
	}
	if n, skipped, err = navdb.LoadVFRFile(navdb.New(), tmp); err != nil {
		a.Opts.Logger.Debug("fshub: not a VFR waypoint file", "file", path, "error", err)
		return 0, 0, fmt.Errorf("%s has no VFR waypoints: its first line must name the columns code, lat and lon", filepath.Base(path))
	}
	if err := os.Rename(tmp, to); err != nil {
		return 0, 0, err
	}
	select {
	case a.vfrGet.ready() <- struct{}{}:
	default:
	}
	return n, skipped, nil
}

// vfrRow puts the button on the source of the VFR waypoints. With no file on
// any host it says what is needed.
func (a *App) vfrRow(src *sysui.BandSource, bandOn bool) {
	can := a.canImportVFR()
	if src.Where == "" {
		if can {
			src.Where = "A CSV file with the columns code, name, lat and lon"
		} else {
			src.Where = "Put a CSV file at " + a.vfrFile()
		}
	}
	if !can || !bandOn || !src.On {
		return
	}
	src.Button, src.ButtonID = "Import", setVFRImport
	if isFile(a.vfrFile()) {
		src.Button = "Replace"
	}
}
