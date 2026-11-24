package bridge

// Cross-language tests: build the bridge's C code (wasm/src) natively with
// gcc and the test stub of MSFS_PlannedRoute.h, then check that Go and C
// agree on messages, FsPlannedRoute conversion and frames. Skipped without
// gcc.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func buildHarness(t *testing.T) string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not found")
	}
	exe := filepath.Join(t.TempDir(), "harness")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	cmd := exec.Command(gcc, "-std=c99", "-Wall", "-Wextra", "-Werror", "-O1",
		"-I", "wasm/test/msfs_stub", "-o", exe,
		"wasm/test/harness.c", "wasm/src/fshub_proto.c", "wasm/src/fshub_route.c", "wasm/src/fshub_calc.c")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	return exe
}

func runHarness(t *testing.T, exe string, args ...string) {
	t.Helper()
	if out, err := exec.Command(exe, args...).CombinedOutput(); err != nil {
		t.Fatalf("harness %v: %v\n%s", args, err, out)
	}
}

func TestCInterop(t *testing.T) {
	exe := buildHarness(t)
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")

	t.Run("selftest", func(t *testing.T) { runHarness(t, exe, "selftest") })

	// Go message -> C FsPlannedRoute -> C message -> Go: same route.
	t.Run("route", func(t *testing.T) {
		want := sampleRoute()
		// names longer than the C arrays would be truncated: keep within them
		if err := os.WriteFile(in, EncodeRoute(SourceEFBQuery, want), 0o644); err != nil {
			t.Fatal(err)
		}
		runHarness(t, exe, "roundtrip", in, out)
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		m, err := DecodeMessage(b)
		if err != nil {
			t.Fatal(err)
		}
		src, got, err := DecodeRouteMsg(m)
		if err != nil {
			t.Fatal(err)
		}
		if src != SourceEFBQuery {
			t.Errorf("source %d", src)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("route mismatch\n got %+v\nwant %+v", got, want)
		}
	})

	// Runway strings through FsRunwayIdentifier.
	t.Run("runways", func(t *testing.T) {
		for _, rw := range []string{"01", "09", "10", "36", "04L", "22R", "18C", "09W", "27A", "27B", "N", "NE", "SW", "NW"} {
			r := Route{DepartureRunway: rw}
			os.WriteFile(in, EncodeRoute(1, r), 0o644)
			runHarness(t, exe, "roundtrip", in, out)
			b, _ := os.ReadFile(out)
			m, _ := DecodeMessage(b)
			_, got, _ := DecodeRouteMsg(m)
			if got.DepartureRunway != rw {
				t.Errorf("runway %q came back %q", rw, got.DepartureRunway)
			}
		}
	})

	// C link fragments -> Go link reassembles.
	t.Run("c-to-go-frames", func(t *testing.T) {
		msg := bigMessage(FramePayload*2 + 333)
		os.WriteFile(in, msg, 0o644)
		runHarness(t, exe, "fragment", in, out)
		frames, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if len(frames) != 3*AreaSize {
			t.Fatalf("%d bytes of frames", len(frames))
		}
		var got [][]byte
		l := NewLink(func([]byte) error { return nil }, func(m []byte) { got = append(got, m) })
		for off := 0; off < len(frames); off += AreaSize {
			l.Receive(frames[off : off+AreaSize])
		}
		if len(got) != 1 || !bytes.Equal(got[0], msg) {
			t.Errorf("reassembled %d messages", len(got))
		}
	})

	// Go link fragments -> C link reassembles.
	t.Run("go-to-c-frames", func(t *testing.T) {
		msg := bigMessage(FramePayload + 7)
		var frames []byte
		var last []byte
		l := NewLink(func(f []byte) error {
			if f[5]&flagACK == 0 {
				frames = append(frames, f...)
				last = bytes.Clone(f)
			}
			return nil
		}, nil)
		l.Send(msg)
		for l.Pending() > 0 {
			// acknowledge the frame just sent
			ack := make([]byte, AreaSize)
			copy(ack, frameMagic)
			ack[4], ack[5] = frameVersion, flagACK
			copy(ack[20:24], last[16:20])
			l.Receive(ack)
		}
		os.WriteFile(in, frames, 0o644)
		runHarness(t, exe, "reassemble", in, out)
		b, _ := os.ReadFile(out)
		if !bytes.Equal(b, msg) {
			t.Errorf("C reassembled %d bytes, want %d", len(b), len(msg))
		}
	})
}
