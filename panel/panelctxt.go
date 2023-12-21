package panel

import (
	"encoding/csv"
	"errors"
	"log/slog"
	"net"
	"strings"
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
	serialRunning   bool
	tcpRunning      bool
	serialPortInUse map[string]port
	tcpPanels       map[string]*Panel
	serialPanels    map[string]*Panel
	shutdown        bool
}

func NewCtxt() (ctxt *PanelCtxt, err error) {
	ctxt = &PanelCtxt{}
	ctxt.panelChannel = make(chan *Panel, 16)
	ctxt.serialPortInUse = make(map[string]port)
	ctxt.tcpPanels = make(map[string]*Panel)
	ctxt.serialPanels = make(map[string]*Panel)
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
	h.serialPortInUse[panel.PortName] = port{name: panel.PortName, retry: time.Now().Add(time.Hour * 24 * 365), panel: panel}
	return panel, nil
}

func (h *PanelCtxt) Shutdown() {
	h.shutdown = true // shutdown serial listener goroutine
	h.ln.Close()      // shutdown tcp listener goroutine

	for _, p := range h.serialPanels {
		p.Close()
	}
	for _, p := range h.tcpPanels {
		delete(h.tcpPanels, p.PortName)
		p.Close()
	}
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
		comm.SetReadtimeout(-1)

		panel = &Panel{Name: records[1], Comm: comm, PanelCtxt: h}

		return panel, nil
	}
	return nil, ErrInvPanel
}
