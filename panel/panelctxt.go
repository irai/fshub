package panel

import (
	"encoding/csv"
	"errors"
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
			panel, err := ctxt.AcceptSerial()
			if err != nil {
				if !ctxt.shutdown {
					slog.Error("fail to accept serial panel", "error", err)
				}
				// continue
				ctxt.panelChannel <- nil
				return
			}
			ctxt.panelChannel <- panel
		}
	}(ctxt)

	go func(ctxt *PanelCtxt) {
		for {
			panel, err := ctxt.AcceptTCP()
			if err != nil {
				if !ctxt.shutdown {
					slog.Error("fail to accept tcp panel", "error", err)
				}
				// continue
				ctxt.panelChannel <- nil
				return
			}
			ctxt.panelChannel <- panel
		}
	}(ctxt)
	return ctxt, nil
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
	for i := 0; i < 32; i++ {
		comm.Write([]byte("panel"))
		comm.SetReadtimeout(time.Second * 1)
		n, err := comm.Read(buffer[:])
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
