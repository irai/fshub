//go:build linux

package display

import (
	"errors"
	"os/exec"
	"strings"
)

// CanPickFile reports whether PickFile works on this host: a desktop with
// zenity or kdialog, one of which most desktops install.
func CanPickFile() bool { return WindowsAvailable() && pickCommand("", "", "") != nil }

// PickFile asks the user for a file that is there, and waits for the answer:
// "" when they cancel. kind and pattern are the files offered first ("CSV
// files", "*.csv"). owner is not used here.
func PickFile(owner *Window, title, kind, pattern string) (string, error) {
	cmd := pickCommand(title, kind, pattern)
	if cmd == nil {
		return "", errors.New("display: install zenity or kdialog to choose a file")
	}
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 { // cancelled
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// pickCommand is the program that shows the dialog, nil with none on the PATH.
func pickCommand(title, kind, pattern string) *exec.Cmd {
	if p, err := exec.LookPath("zenity"); err == nil {
		return exec.Command(p, "--file-selection", "--title="+title, "--file-filter="+kind+" | "+pattern, "--file-filter=All files | *")
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		return exec.Command(p, "--title", title, "--getopenfilename", ".", kind+" ("+pattern+")")
	}
	return nil
}
