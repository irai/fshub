package xplane

import (
	"bytes"
	"fmt"
	"log/slog"
	"math"
	"net"
	"strconv"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

var ErrNotRunning = fmt.Errorf("not running")

var _ fs.FlightSimulatorInterface = &XPlane12{}

// XPlane12 implements the FlightSimulatorInterface for Xplane 12.
// All available commands are listed in the <installation_dir>\Resources\plugins\Commands.txt
type XPlane12 struct {
	hostAddr         net.UDPAddr
	conn             *net.UDPConn //
	conn49707        net.Conn     //
	aircraft         fs.AircraftDefinition
	coreInstruments  fs.CoreInstruments
	flight           fs.Flight
	notification     *fs.Notification
	ActiveRadio      xplaneRadio
	com1Radio        xplaneRadio
	com2Radio        xplaneRadio
	radioNavSelected xplaneRadio // G1000 digital selection of nav1 or nav2
	radioNav1        xplaneRadio
	radioNav2        xplaneRadio
	aircraftRadio    fs.Radio
	shutdown         bool
}

type xplaneRadio struct {
	Name     string
	wholeInc string
	wholeDec string
	fracInc  string
	fracDec  string
	swap     string
}

func NewXplane12Handler() (h *XPlane12, err error) {
	if !XplaneIsRunning() {
		return nil, fmt.Errorf("xplane %w", ErrNotRunning)
	}
	return NewXplane12Client()
}

func NewXplane12Client() (h *XPlane12, err error) {
	h = &XPlane12{}
	if h.hostAddr.IP, err = lookupHostIPAddress(); err != nil {
		return nil, err
	}
	h.hostAddr.Port = localUDPPort

	h.conn, err = net.ListenUDP("udp", &h.hostAddr)
	if err != nil {
		return nil, err
	}

	multicastAddr := "239.255.1.1:49707"

	h.conn49707, err = net.Dial("udp", multicastAddr)
	if err != nil {
		return nil, err
	}

	h.notification = fs.NewNotification()
	h.com1Radio = xplaneRadio{
		Name:     "COM1",
		wholeInc: "sim/radios/stby_com1_coarse_up",
		wholeDec: "sim/radios/stby_com1_coarse_down",
		fracInc:  "sim/radios/stby_com1_fine_up",
		fracDec:  "sim/radios/stby_com1_fine_down",
		swap:     "sim/radios/com1_standy_flip",
	}
	h.com2Radio = xplaneRadio{
		Name:     "COM2",
		wholeInc: "sim/radios/stby_com2_coarse_up",
		wholeDec: "sim/radios/stby_com2_coarse_down",
		fracInc:  "sim/radios/stby_com2_fine_up",
		fracDec:  "sim/radios/stby_com2_fine_down",
		swap:     "sim/radios/com2_standy_flip",
	}
	h.ActiveRadio = h.com1Radio

	h.radioNav1 = xplaneRadio{
		Name:     "NAV1",
		wholeInc: "sim/radios/stby_nav1_coarse_up",
		wholeDec: "sim/radios/stby_nav1_coarse_down",
		fracInc:  "sim/radios/stby_nav1_fine_up",
		fracDec:  "sim/radios/stby_nav1_fine_down",
		swap:     "sim/radios/nav1_standy_flip",
	}

	h.radioNav2 = xplaneRadio{
		Name:     "NAV2",
		wholeInc: "sim/radios/stby_nav2_coarse_up",
		wholeDec: "sim/radios/stby_nav2_coarse_down",
		fracInc:  "sim/radios/stby_nav2_fine_up",
		fracDec:  "sim/radios/stby_nav2_fine_down",
		swap:     "sim/radios/nav2_standy_flip",
	}
	h.radioNavSelected = h.radioNav1

	h.aircraftRadio = fs.Radio{Transponder: "1200", TransponderState: fs.TransponderStateOff, NavName: "NAV1", ComName: "COM1"}

	return h, nil
}

func (h *XPlane12) Close() error {
	if !h.shutdown {
		h.shutdown = true
		h.conn.Close()
		h.conn49707.Close()
	}
	return nil
}

func (h *XPlane12) Name() string {
	return "xplane"
}

func (h *XPlane12) GetCoreInstruments() fs.CoreInstruments {
	return h.coreInstruments
}

func (h *XPlane12) GetFlight() fs.Flight {
	return fs.Flight{}
}

func (h *XPlane12) GetLandingGear() fs.LandingGear {
	return fs.LandingGear{}
}

func (h *XPlane12) GetEngines() []fs.Engine {
	return []fs.Engine{}
}

func (h *XPlane12) GetAutopilot() fs.Autopilot {
	return fs.Autopilot{}
}

func (h *XPlane12) GetWeather() fs.Weather {
	return fs.Weather{}
}

func (h *XPlane12) GetRadio() fs.Radio {
	h.aircraftRadio.ComName = h.ActiveRadio.Name
	h.aircraftRadio.NavName = h.radioNavSelected.Name
	return h.aircraftRadio
}

func (h *XPlane12) SetComRadio(name string) {
	switch name {
	case "COM1":
		h.ActiveRadio = h.com1Radio
		h.aircraftRadio.ComName = "COM1"
	case "COM2":
		h.ActiveRadio = h.com2Radio
		h.aircraftRadio.ComName = "COM2"
	default:
		h.ActiveRadio = h.com1Radio
		h.aircraftRadio.ComName = "COM1"
	}
	h.notification.Notify(fs.NotificationRadio)
}

func (h *XPlane12) SetNavRadio(name string) {
	switch name {
	case "NAV1":
		h.radioNavSelected = h.radioNav1
		h.aircraftRadio.NavName = "NAV1"
	case "NAV2":
		h.radioNavSelected = h.radioNav2
		h.aircraftRadio.NavName = "NAV2"
	default:
		h.radioNavSelected = h.radioNav1
		h.aircraftRadio.NavName = "NAV1"
	}
	h.notification.Notify(fs.NotificationRadio)
}

func (h *XPlane12) RegisterNotification(id string, notification string, f func() error) error {
	return h.notification.Register(id, notification, f)
}

func (h *XPlane12) IsFlying() bool {
	return false
}

func (h *XPlane12) FSSet(variable fs.Variable, index uint32, value float32) error {
	return xplaneActions[variable.ID].set(h, index, value)
}

func (h *XPlane12) FSSetString(variable fs.Variable, index uint32, value string) error {
	return xplaneActions[variable.ID].setString(h, index, value)
}

func (h *XPlane12) FSInc(variable fs.Variable, index uint32, value float32) error {
	return xplaneActions[variable.ID].inc(h, index, value)
}

func (h *XPlane12) ListenAndServe() error {

	// request data packets
	if err := h.sendISE4(h.hostAddr); err != nil {
		return err
	}
	if err := h.sendDSEL([]int{3, 17, 20}); err != nil {
		return err
	}

	// request data refs
	go func() {
		time.Sleep(time.Millisecond * 150) // wait for reader to start
		for _, dataref := range aircraftDataRefs {
			if err := h.sendRREF(dataref.freq, dataref.id, dataref.name); err != nil {
				slog.Error("error sending RREF", "dataref", dataref, "err", err)
			}
		}

	}()

	for {
		buffer := make([]byte, 1024)
		n, addr, err := h.conn.ReadFrom(buffer)
		if err != nil {
			if h.shutdown {
				return nil
			}
			return err
		}
		if n < 5 {
			slog.Info("received invalid packet", "from", addr, "packet", buffer)
			continue
		}
		switch {
		case bytes.Equal(buffer[:4], xplaneDATA[:4]):
			h.processDATA(buffer[:n])
		case bytes.Equal(buffer[:4], xplaneRREF[:4]):
			h.processRREF(buffer[:n])
		default:
			slog.Info("received unknown packet", "from", addr, "len", n, "packet", buffer[:n])
		}
	}
}

func (h *XPlane12) processDATA(b []byte) {
	previous := h.coreInstruments
	b = b[5:] // remove DATA0x00
	n := len(b) / cmdDataPacketLen
	for i := 0; i < n; i++ {
		packet := dataPacket(b[i*cmdDataPacketLen:])
		if len(packet) < cmdDataPacketLen {
			slog.Info("received invalid cmdData packet", "packet", b, "len", len(packet))
			break
		}
		// slog.Info("received cmdData packet", "len", n, "type", packet.Type(), "packet", b)
		switch packet.Type() {
		case 3:
			h.coreInstruments.IAS = float64(packet.Float32_1())
		case 17:
			h.coreInstruments.PitchDegrees = float64(packet.Float32_1())
			h.coreInstruments.RollDegrees = float64(packet.Float32_2())
			h.coreInstruments.HeadingIndicatorTrue = float64(packet.Float32_3()) // heading true
			h.coreInstruments.HeadingIndicator = float64(packet.Float32_5())     // heading magnetic
			h.coreInstruments.MagneticVariation = float64(packet.Float32_6())    // magnetic variation
			// h.coreInstruments.MagneticCompass = float64(packet.Float32_6()) // magnetic compass
		case 20:
			h.coreInstruments.Latitude = float64(packet.Float32_1())
			h.coreInstruments.Longitude = float64(packet.Float32_2())
			h.coreInstruments.IndicatedAltitute = float64(packet.Float32_3())
			h.flight.OriginLatitude = float64(packet.Float32_7())
			h.flight.OriginLongitude = float64(packet.Float32_8())
			// h.coreInstruments.IndicatedAltitute = float64(packet.Float32_6()) //p-alt,ftMSL
		default:
			slog.Info("received unknown data packet", "len", len(packet), "type", packet.Type(), "packet", packet.String())
		}
	}
	if previous != h.coreInstruments {
		// slog.Info("core instruments changed", "previous", previous, "current", h.coreInstruments)
		h.notification.Notify(fs.NotificationCoreInstruments)
	}
}

func (h *XPlane12) processRREF(b []byte) {
	b = b[5:]
	n := len(b) / 8
	radioChanged := false
	for i := 0; i < n; i++ {
		id := int32(simconnect.ToUint32(b[i*8:]))
		value := math.Float32frombits(simconnect.ToUint32(b[i*8+4:]))

		switch id {
		case varNumEngines.id:
			h.aircraft.NumberofEngines = int(value)

		case varAircraftFlapsPos.id:
			h.aircraft.NumberFlapPositions = int(value)
		case varAircraftTitle.id:
			h.aircraft.Title = simconnect.ToString(b[i*8 : i*8+250])
		case varAircraftRadioCom1.id:
			previous := h.aircraftRadio.Com1ActiveFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Com1ActiveFreq = v
			if previous != h.aircraftRadio.Com1ActiveFreq {
				radioChanged = true
			}
		case varAircraftRadioCom2.id:
			previous := h.aircraftRadio.Com2ActiveFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Com2ActiveFreq = v
			if previous != h.aircraftRadio.Com2ActiveFreq {
				radioChanged = true
			}
		case varAircraftRadioNav1.id:
			previous := h.aircraftRadio.Nav1ActiveFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Nav1ActiveFreq = v
			if previous != h.aircraftRadio.Nav1ActiveFreq {
				radioChanged = true
			}

		case varAircraftRadioNav2.id:
			previous := h.aircraftRadio.Nav2ActiveFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Nav2ActiveFreq = v
			if previous != h.aircraftRadio.Nav2ActiveFreq {
				radioChanged = true
			}
		case varAircraftRadioCom1Standby.id:
			previous := h.aircraftRadio.Com1StandbyFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Com1StandbyFreq = v
			if previous != h.aircraftRadio.Com1StandbyFreq {
				radioChanged = true
			}
		case varAircraftRadioCom2Standby.id:
			previous := h.aircraftRadio.Com2StandbyFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Com2StandbyFreq = v
			if previous != h.aircraftRadio.Com2StandbyFreq {
				radioChanged = true
			}
		case varAircraftRadioNav1Standby.id:
			previous := h.aircraftRadio.Nav1StandbyFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Nav1StandbyFreq = v
			if previous != h.aircraftRadio.Nav1StandbyFreq {
				radioChanged = true
			}

		case varAircraftRadioNav2Standby.id:
			previous := h.aircraftRadio.Nav2StandbyFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Nav2StandbyFreq = v
			if previous != h.aircraftRadio.Nav2StandbyFreq {
				radioChanged = true
			}

		default:
			slog.Debug("received unknown RREF packet", "id", id, "value", value)
		}

	}
	if radioChanged {
		h.aircraftRadio.ComName = h.ActiveRadio.Name
		h.aircraftRadio.NavName = h.radioNavSelected.Name
		h.notification.Notify(fs.NotificationRadio)
	}
}
