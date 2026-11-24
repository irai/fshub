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
	mu              sync.RWMutex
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
			if ctxt.shutdown {
				ctxt.panelChannel <- nil
				return
			}
			panel, err := ctxt.AcceptSerial()
			if err != nil {
				if ctxt.shutdown {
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
			if ctxt.shutdown {
				ctxt.panelChannel <- nil
				return
			}
			panel, err := ctxt.AcceptTCP()
			if err != nil {
				if ctxt.shutdown {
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

func (h *PanelCtxt) Shutdown() {
	h.shutdown = true // shutdown serial listener goroutine
	h.ln.Close()      // shutdown tcp listener goroutine

	panels := make([]*Panel, 0, len(h.panels))
	h.mu.RLock()
	for _, p := range h.panels {
		panels = append(panels, p)
	}
	h.mu.RUnlock()
	for _, p := range panels {
		p.Close()
	}
}

func (h *PanelCtxt) getPanel(id string) (*Panel, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	x, ok := h.panels[id]
	return x, ok
}

func (h *PanelCtxt) setPanel(id string, panel *Panel) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.panels[id] = panel
}

func (h *PanelCtxt) delPanel(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.panels, id)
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
