package csvpanel

import (
	"context"
	"log/slog"
	"net"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panel"
)

// Host accepts legacy panels on USB serial and TCP :8080 and puts each on
// the bus while it is connected. Every instance runs one, so a panel works
// plugged into any fshub host.
func Host(ctx context.Context, in *bus.Instance, log *slog.Logger) error {
	pc, err := panel.NewCtxt()
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		pc.Shutdown()
	}()
	for {
		p, err := pc.Accept()
		if err != nil {
			return nil
		}
		a := New(p)
		a.log = log
		key := "csv:" + p.Name + "@" + portKey(p.PortName)
		log.Info("csvpanel: panel connected", "name", p.Name, "port", p.PortName, "key", key)
		in.AddPanel(key, a)
		go func() {
			select {
			case <-a.Done():
			case <-ctx.Done():
			}
			p.Close()
			in.RemovePanel(key)
			log.Info("csvpanel: panel disconnected", "name", p.Name)
		}()
	}
}

// portKey keeps the part of a port name that is stable across reconnects:
// the serial port (COM5, /dev/ttyACM0) or the TCP peer's host.
func portKey(port string) string {
	if h, _, err := net.SplitHostPort(port); err == nil {
		return h
	}
	return strings.TrimSpace(port)
}
