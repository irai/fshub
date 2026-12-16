//go:build !windows

package sound

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Linux and other Unix systems: the players on the PATH, found once.

var (
	tonePlayers  = [][]string{{"paplay"}, {"pw-play"}, {"aplay", "-q"}}
	voicePlayers = [][]string{{"spd-say", "-w"}, {"espeak-ng"}, {"espeak"}}
)

type unixBackend struct {
	toneCmd, voiceCmd []string
	wavPath           string // the tone, written once to a file the players read
}

func newBackend() backend {
	return &unixBackend{toneCmd: find(tonePlayers), voiceCmd: find(voicePlayers)}
}

// find returns the first command whose program is on the PATH.
func find(cmds [][]string) []string {
	for _, c := range cmds {
		if _, err := exec.LookPath(c[0]); err == nil {
			return c
		}
	}
	return nil
}

func (b *unixBackend) tone(wav []byte) error {
	if b.toneCmd == nil {
		return errors.New("no sound player found (paplay, pw-play or aplay)")
	}
	if b.wavPath == "" {
		f, err := os.CreateTemp("", "fshub-tone-*.wav")
		if err != nil {
			return err
		}
		_, err = f.Write(wav)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(f.Name())
			return err
		}
		b.wavPath = f.Name()
	}
	return run(b.toneCmd, b.wavPath)
}

func (b *unixBackend) say(text string) error {
	if b.voiceCmd == nil {
		return errors.New("no speech program found (spd-say, espeak-ng or espeak)")
	}
	return run(b.voiceCmd, text)
}

func (b *unixBackend) close() {
	if b.wavPath != "" {
		os.Remove(b.wavPath)
	}
}

// run runs cmd with arg and waits for it.
func run(cmd []string, arg string) error {
	c := exec.Command(cmd[0], append(cmd[1:], arg)...)
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(cmd[0]), err, out)
	}
	return nil
}
