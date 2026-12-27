package panel

import (
	"encoding/csv"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvPanel      = errors.New("invalid panel identifier")
	ErrPanelShutdown = errors.New("panel shutdown")
	ErrPortClosed    = errors.New("port closed")
)

type port struct {
	name  string
	panel *Panel
	retry time.Time
	// lastErr is the last failure on a port that is not a panel, so the
	// scanner logs it once instead of on every retry.
	lastErr string
}

type PanelCtxt struct {
	ln              net.Listener
	panelChannel    chan *Panel
	tcpPort         string
	serialPortInUse map[string]port
	panels          map[string]*Panel // key is panel id (name:port)
	shutdown        bool
	mu              sync.RWMutex // guards ln, shutdown and both maps
}

func NewCtxt() (ctxt *PanelCtxt, err error) {
	ctxt = &PanelCtxt{}
	ctxt.panelChannel = make(chan *Panel, 16)
	ctxt.serialPortInUse = make(map[string]port)
	ctxt.panels = make(map[string]*Panel)
	ctxt.tcpPort = ":8080"
	ctxt.ln, err = net.Listen("tcp", ctxt.tcpPort)
	if err != nil {
		return nil, err
	}

	go func(ctxt *PanelCtxt) {
		for {
			if ctxt.isShutdown() {
				ctxt.panelChannel <- nil
				return
			}
			panel, err := ctxt.AcceptSerial()
			if err != nil {
				if ctxt.isShutdown() {
					ctxt.panelChannel <- nil
					return
				}
				slog.Error("fail to accept serial panel", "error", err)
				time.Sleep(time.Second * 5)
				continue
			}
			ctxt.panelChannel <- panel
		}
	}(ctxt)

	go func(ctxt *PanelCtxt) {
		for {
			if ctxt.isShutdown() {
				ctxt.panelChannel <- nil
				return
			}
			panel, err := ctxt.AcceptTCP()
			if err != nil {
				if ctxt.isShutdown() {
					ctxt.panelChannel <- nil
					return
				}
				if listenerClosed(err) {
					if reopenErr := ctxt.reopenTCP(); reopenErr != nil {
						slog.Error("fail to reopen tcp panel listener", "error", reopenErr)
						time.Sleep(time.Second)
					}
					continue
				}
				slog.Error("fail to accept tcp panel", "error", err)
				time.Sleep(time.Second)
				continue
			}
			ctxt.panelChannel <- panel
		}
	}(ctxt)
	return ctxt, nil
}

func listenerClosed(err error) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	return strings.Contains(err.Error(), "use of closed network connection")
}

func (h *PanelCtxt) reopenTCP() error {
	h.mu.Lock()
	old := h.ln
	h.ln = nil
	h.mu.Unlock()
	if old != nil {
		old.Close()
	}
	ln, err := net.Listen("tcp", h.tcpPort)
	if err != nil {
		return err
	}
	h.mu.Lock()
	if h.shutdown {
		h.mu.Unlock()
		ln.Close()
		return nil
	}
	h.ln = ln
	h.mu.Unlock()
	return nil
}

func (h *PanelCtxt) Accept() (*Panel, error) {
	panel := <-h.panelChannel
	if panel == nil {
		return nil, ErrPanelShutdown
	}
	return panel, nil
}

func (h *PanelCtxt) isShutdown() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.shutdown
}

// Shutdown stops accepting panels and closes all registered connections.
func (h *PanelCtxt) Shutdown() {
	h.mu.Lock()
	h.shutdown = true
	ln := h.ln
	panels := make([]*Panel, 0, len(h.panels))
	for _, p := range h.panels {
		panels = append(panels, p)
	}
	h.mu.Unlock()

	if ln != nil {
		ln.Close()
	}
	for _, p := range panels {
		p.Close()
	}
}

// A panel that finishes identifying after the shutdown snapshot must
// close here, since Shutdown won't see it.
func (h *PanelCtxt) register(p *Panel) (*Panel, error) {
	h.mu.Lock()
	if h.shutdown {
		h.mu.Unlock()
		p.Comm.Close()
		return nil, ErrPanelShutdown
	}
	previous := h.panels[p.Id]
	h.panels[p.Id] = p
	if _, ok := p.Comm.(*SerialTransport); ok {
		h.serialPortInUse[p.PortName] = port{name: p.PortName, panel: p}
	}
	h.mu.Unlock()

	// A TCP peer can reuse its address before its old handler calls Close.
	// The old handler no longer owns this ID, so release its connection here.
	if previous != nil && previous != p {
		previous.Comm.Close()
	}
	return p, nil
}

// Only the caller that removes this connection closes its transport.
// A reconnected panel can already have the same ID.
func (h *PanelCtxt) unregister(p *Panel) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.panels[p.Id] != p {
		return false
	}
	delete(h.panels, p.Id)
	if h.serialPortInUse[p.PortName].panel == p {
		delete(h.serialPortInUse, p.PortName)
	}
	return true
}

func (h *PanelCtxt) identify(comm Transport) (panel *Panel, err error) {
	var buffer [1024]byte
	timeouts := 0
	for i := 0; i < 32; i++ {
		comm.Write([]byte("panel"))
		comm.SetReadtimeout(time.Second * 1)
		n, err := comm.Read(buffer[:])
		// a panel answers within a second; allow a few for one that is
		// still starting, but don't hold a silent port for long
		if errors.Is(err, ErrTimeout) && timeouts < 2 {
			timeouts++
			continue
		}
		if err != nil {
			return panel, err
		}
		reader := csv.NewReader(strings.NewReader(string(buffer[:n])))

		records, err := reader.Read()
		if err != nil {
			return nil, err
		}
		if len(records) <= 1 {
			slog.Debug("invalid msg", "msg", string(buffer[:n]))
			return nil, ErrMsgInvalid
		}
		if records[0] != "panel" {
			slog.Error("panel id invalid identifier")
			continue
		}
		if len(records) < 4 {
			slog.Error("invalid panel request", slog.String("panel", records[1]), slog.Any("msg", records))
			continue
		}
		comm.SetReadtimeout(-1)

		panel = &Panel{Name: records[1], Protocol: records[2], Version: records[3], Comm: comm, PanelCtxt: h}

		return panel, nil
	}
	return nil, ErrInvPanel
}
