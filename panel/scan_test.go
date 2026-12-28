package panel

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"go.bug.st/serial/enumerator"
)

// A USB serial device that is not a panel is retried, but its failure is
// logged once; it is logged again after an unplug or a different error.
func TestPortFailedLogsOnce(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	defer slog.SetDefault(old)

	h := &PanelCtxt{serialPortInUse: map[string]port{}}
	count := func() int { return strings.Count(buf.String(), "port=COM4") }

	for i := 0; i < 5; i++ {
		h.portFailed("COM4", "not a panel", ErrMsgInvalid)
	}
	if n := count(); n != 1 {
		t.Fatalf("logged %d times, want 1:\n%s", n, buf.String())
	}
	if !h.portInUse("COM4") {
		t.Fatal("failed port will be retried immediately")
	}
	h.portFailed("COM4", "not a panel", errors.New("access denied"))
	if n := count(); n != 2 {
		t.Fatalf("a new error: logged %d times, want 2", n)
	}

	h.forgetGonePorts(nil) // COM4 unplugged
	if _, ok := h.serialPortInUse["COM4"]; ok {
		t.Fatal("unplugged port still remembered")
	}
	h.portFailed("COM4", "not a panel", errors.New("access denied"))
	if n := count(); n != 3 {
		t.Fatalf("after replug: logged %d times, want 3", n)
	}

	// a port with a panel on it is kept while present
	h.serialPortInUse["COM5"] = port{name: "COM5", panel: &Panel{}}
	h.forgetGonePorts([]*enumerator.PortDetails{{Name: "COM5"}})
	if _, ok := h.serialPortInUse["COM5"]; !ok {
		t.Fatal("panel port forgotten")
	}
}
