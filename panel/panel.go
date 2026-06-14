// Package panel implements a simple panel protocol to communicate with a flight simulator panel. The protocol is focused on handling
// panel inputs such as switches, pots and rotaries.
// The protocol is based on a simple CSV message format and each message is terminated with a new line character.
// The first field in a message is always the message identifier.
package panel

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"log/slog"
)

const ON = 0
const OFF = 1

type Panel struct {
	Id        string
	Name      string
	Protocol  string
	Version   string
	Flags     byte
	PortName  string
	Comm      Transport
	PanelCtxt *PanelCtxt
	writeMu   sync.Mutex
}

func (h *Panel) Close() error {
	if _, found := h.PanelCtxt.getPanel(h.Id); !found {
		return nil
	}
	slog.Info("panel disconnected", slog.String("id", h.Id))
	h.PanelCtxt.delPanel(h.Id)

	if _, ok := h.Comm.(*SerialTransport); ok {
		delete(h.PanelCtxt.serialPortInUse, h.PortName)
	}
	h.Comm.Close()
	return nil
}

var crc8Table = MakeTable(0x07)

func (panel *Panel) ReadMsg() (fields []string, err error) {
	msg := make([]byte, 1024)
	n, err := panel.Comm.Read(msg[:])
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, ErrPortClosed) { // usb disconnected
			slog.Debug("usb disconnected", slog.String("id", panel.Id))
			return nil, err
		}
		return nil, err
	}
	if n == 0 {
		return nil, ErrMsgInvalid
	}

	reader := csv.NewReader(strings.NewReader(string(msg[:n])))
	if fields, err = reader.Read(); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, ErrMsgInvalid
		}
		return nil, err
	}

	// TODO: remove this after transitioning all panels to usb -  Oct 2024
	//       checksum is not needed for USB connections
	if strings.Contains(panel.Protocol, "serial") {
		// validate checksum for serial connections
		// TODO: move this to SerialTransport
		if _, ok := panel.Comm.(*SerialTransport); ok {
			if len(fields) <= 2 { // must have id and checksum
				return nil, fmt.Errorf("invalid msg [%s]: %w", string(msg[:n]), ErrMsgInvalid)
			}
			cs1, _ := strconv.Atoi(fields[len(fields)-1]) // checksum
			tmp := msg[:n-len(fields[len(fields)-1])]
			cs2 := Checksum(tmp, crc8Table) // check checksum
			if uint8(cs1) != cs2 {
				slog.Info("buffer", slog.String("msg", string(tmp)))
				slog.Error("invalid checksum", slog.String("msg", string(msg[:n])), slog.Int("got", cs1), slog.Int("want", int(cs2)))
				return nil, fmt.Errorf("invalid checksum: %w", ErrMsgInvalid)
			}
			fields = fields[:len(fields)-1] // remove checksum
		}
	}
	return fields, nil
}

func (panel *Panel) WriteMsg(msg []string) error {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	writer.UseCRLF = false

	if err := writer.Write(msg); err != nil {
		return err
	}
	writer.Flush()

	panel.writeMu.Lock()
	defer panel.writeMu.Unlock()
	_, err := panel.Comm.Write(buffer.Bytes())
	return err
}
