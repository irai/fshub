//go:build !windows && !linux

package display

// CanPickFile reports whether PickFile works on this host.
func CanPickFile() bool { return false }

// PickFile fails here.
func PickFile(owner *Window, title, kind, pattern string) (string, error) { return "", ErrNoWindows }
