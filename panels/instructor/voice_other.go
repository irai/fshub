//go:build !windows

package instructor

// newSpeaker returns nil: this system has no voice fshub can count on.
func newSpeaker() speaker { return nil }
