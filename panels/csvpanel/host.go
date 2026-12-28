package csvpanel

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panel"
	"github.com/irai/fshub/panels/native"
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
		if native.IsNative(p.Protocol) {
			go hostNative(ctx, in, log, p)
			continue
		}
		a := New(p)
		a.log = log
		key := "csv:" + p.Name + "@" + portKey(p.PortName)
		log.Info("csvpanel: panel connected", "name", p.Name, "port", p.PortName, "key", key)
		in.AddPanel(key, a)
		go func() {
			release(ctx, in, key, a, p.Close)
			log.Info("csvpanel: panel disconnected", "name", p.Name)
		}()
	}
}

// connected is a panel on the bus that lives as long as its connection.
type connected interface {
	bus.Panel
	Done() <-chan struct{}
}

// release waits for the connection of p, added under key, to end, then
// closes it and takes p off the bus. The key is the same after a reconnect,
// so by then it can belong to the panel's new connection, which stays.
func release(ctx context.Context, in *bus.Instance, key string, p connected, closeConn func() error) {
	select {
	case <-p.Done():
	case <-ctx.Done():
	}
	closeConn()
	in.RemovePanelIf(key, p)
}

// portKey keeps the part of a port name that is stable across reconnects:
// the serial port (COM5, /dev/ttyACM0) or the TCP peer's host.
func portKey(port string) string {
	if h, _, err := net.SplitHostPort(port); err == nil {
		return h
	}
	return strings.TrimSpace(port)
}

// hostNative switches a panel that answered identify with "fsbus-*" to the
// binary link and puts it on the bus.
func hostNative(ctx context.Context, in *bus.Instance, log *slog.Logger, p *panel.Panel) {
	raw, ok := p.Comm.(interface {
		Raw() (*bufio.Reader, io.Writer)
	})
	if !ok {
		p.Close()
		return
	}
	r, w := raw.Raw()
	px, err := native.Open(r, w, p.Close, 3*time.Second)
	if err != nil {
		log.Error("native: panel did not describe itself", "name", p.Name, "port", p.PortName, "error", err)
		p.Close()
		return
	}
	key := "usb:" + p.Name + "@" + portKey(p.PortName)
	log.Info("native: fsbus panel connected", "name", p.Name, "type", px.Descriptor().Type, "port", p.PortName)
	in.AddPanel(key, px)
	release(ctx, in, key, px, p.Close)
	log.Info("native: panel disconnected", "name", p.Name)
}
