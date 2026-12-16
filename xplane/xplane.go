package xplane

import (
	"bytes"
	"fmt"
	"log/slog"
	"math"
	"net"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

var ErrNotRunning = fmt.Errorf("not running")

// silenceTimeout is how long ListenAndServe waits for a packet before it
// decides X-Plane has quit. It is long enough to ride out the pause while
// X-Plane loads a flight or scenery.
const silenceTimeout = 20 * time.Second

var _ fs.FlightSimulatorInterface = &XPlane12{}

// XPlane12 implements the FlightSimulatorInterface for Xplane 12.
// All available commands are listed in the <installation_dir>\Resources\plugins\Commands.txt
type XPlane12 struct {
	hostAddr         net.UDPAddr
	conn             *net.UDPConn
	aircraft         fs.AircraftDefinition
	coreInstruments  fs.CoreInstruments
	flight           fs.Flight
	ActiveRadio      xplaneRadio
	com1Radio        xplaneRadio
	com2Radio        xplaneRadio
	radioNavSelected xplaneRadio
	radioNav1        xplaneRadio
	radioNav2        xplaneRadio
	aircraftRadio    fs.Radio
	autopilot        fs.Autopilot
	weather          fs.Weather
	engines          [4]fs.Engine
	airframe         fs.Airframe // engine.go
	airframeOK       bool
	apExtra          apExtra // engine.go
	navigation       fs.Navigation
	gpsFlightPlan    fs.FlightPlan
	fplLegCount      int
	fplIdents        map[int]string
	rref             xplaneRREFValues
	onGround         bool
	shutdown         bool
	traffic          xpTraffic    // TCAS targets (traffic.go)
	demand           xpDemand     // dataref rates per group (demand.go)
	coreAt           atomic.Int64 // Unix ms of the last DATA packet (fs.SampleTimer)
	watches          xpWatches    // aircraft profile datarefs (datarefio.go)
	failures         xpFailures   // instructor failures (instructor.go)
	paused           atomic.Bool  // sim/time/paused (instructor.go)
	ctl              xpControls   // fshub's autopilot servos (controls.go)
	audio            xpAudio      // audio panel (audio.go)

	// X-Plane's address, from its answer to the version probe (dest,
	// fromXPlane in xplane_api.go): xp is where the link sends, xpSrc where
	// X-Plane's RREF data comes from. xpSrc and otherWarned belong to the
	// reader goroutine.
	xp          atomic.Pointer[net.UDPAddr]
	xpSrc       string
	otherWarned bool
	dataIgnored map[string]bool // DATA senders logged once each
}

type xplaneRREFValues struct {
	vvi                float32
	slipDeg            float32
	turnRateDeg        float32
	baroInHg           float32
	groundTrack        float32 // hpath: true ground track, degrees
	groundSpeedMS      float32
	haveGroundSpeed    bool
	zuluTime           float32
	oat                float32
	windSpeedKts       float32
	windDirDeg         float32
	engineRPM          float32
	engineOilPress     float32
	engineOilTemp      float32
	engineFuelFlow     float32
	engineEGT          float32
	engineVacuum       float32
	apMode             float32
	apHeadingMode      float32
	apAltitudeMode     float32
	apHdgHoldStat      float32
	apAltHoldStat      float32
	apHeadingDial      float32
	apAltitudeDial     float32
	apAltitudeHoldFt   float32
	apAltHoldIsAltSel  float32
	apVVIDial          float32
	apApproachStatus   float32
	hsiSelector        float32
	hsiHdefDots        float32
	gpsHdefDots        float32
	nav1HdefDots       float32
	nav2HdefDots       float32
	nav1Course         float32
	nav2Course         float32
	gpsCourse          float32
	gpsRelativeHeading float32
	gpsSequencing      float32
	gpsBearing         float32
	gpsDistance        float32
	gpsXtk             float32
	destinationIndex   float32
	transponderCode    float32
	transponderMode    float32
	gpsVdefDots        float32

	// NAV radios, [0] NAV1 and [1] NAV2
	navToFrom     [2]float32 // 0 flag, 1 TO, 2 FROM
	navVdefDots   [2]float32
	navBearing    [2]float32 // magnetic, to the station
	navDMEDist    [2]float32 // NM
	navHasDME     [2]float32
	navHorizontal [2]float32 // lateral signal received
	navVertical   [2]float32 // glideslope received
	navID         [2][navIDLen]byte
	title         [titleLen]byte // acf_ui_name, NUL terminated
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
	// X-Plane runs on this host (fshub connects only to a local simulator),
	// so X-Plane sends its data to the loopback address, and fshub listens
	// on every interface. The host name's first address is not a safe
	// choice: on a PC with a VPN or a virtual switch it can be a link-local
	// address X-Plane's replies never reach (found 2026-11-26: Tailscale's
	// 169.254.x.x).
	h.hostAddr = net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: localUDPPort}

	h.conn, err = net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: localUDPPort})
	if err != nil {
		return nil, err
	}

	h.fplIdents = make(map[int]string)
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
		h.unsubscribeAll()
		h.conn.Close()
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
	n := h.aircraft.NumberofEngines
	if n < 1 {
		n = 1
	}
	if n > 4 {
		n = 4
	}
	engines := make([]fs.Engine, n)
	for i := 0; i < n; i++ {
		engines[i] = h.engines[i]
	}
	return engines
}

func (h *XPlane12) GetAutopilot() fs.Autopilot {
	return h.autopilot
}

func (h *XPlane12) GetWeather() fs.Weather {
	return h.weather
}

func (h *XPlane12) GetNavigation() fs.Navigation {
	return h.navigation
}

func (h *XPlane12) GetFlightPlan() fs.FlightPlan {
	return h.gpsFlightPlan
}

func (h *XPlane12) GetRadio() fs.Radio {
	h.aircraftRadio.ComName = h.ActiveRadio.Name
	h.aircraftRadio.NavName = h.radioNavSelected.Name
	return h.aircraftRadio
}

// SetComRadio notes which COM radio the pilot talks on. It sends nothing:
// SetTransmitter (audio.go) moves the transmitter, and X-Plane's read-back
// ends here.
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
	h.rebuildNavigation()
}

func (h *XPlane12) IsFlying() bool {
	return !h.onGround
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

// GroundVelocity implements fs.GroundVelocityReporter: groundspeed and
// hpath (the true track the aircraft flies) from the flight model.
func (h *XPlane12) GroundVelocity() (gsKt, trackTrue float64, ok bool) {
	return float64(h.rref.groundSpeedMS) * 1.943844, h.trackTrue(), h.rref.haveGroundSpeed
}

// minTrackMS is the ground speed (1 m/s, about 2 kt) below which hpath is
// noise: it is the direction of the velocity, which turns at random when
// the aircraft is stopped.
const minTrackMS = 1

// trackTrue is the true ground track, or the true heading below minTrackMS.
func (h *XPlane12) trackTrue() float64 {
	if h.rref.groundSpeedMS < minTrackMS {
		return math.Mod(h.coreInstruments.HeadingIndicatorTrue+360, 360)
	}
	return math.Mod(float64(h.rref.groundTrack)+360, 360)
}

func (h *XPlane12) ListenAndServe() error {

	// request data packets
	if err := h.sendISE4(h.hostAddr); err != nil {
		return err
	}
	if err := h.sendDSEL([]int{3, 17, 20}); err != nil {
		return err
	}

	// find X-Plane's own address (fromXPlane), then request data refs from
	// it alone
	go func() {
		time.Sleep(time.Millisecond * 150) // wait for reader to start
		for h.xp.Load() == nil {
			if h.shutdown {
				return
			}
			if err := h.sendRREF(1, probeID, probeDataref); err != nil {
				slog.Error("xplane: version probe", "err", err)
			}
			time.Sleep(500 * time.Millisecond)
		}
		for _, dataref := range aircraftDataRefs {
			if err := h.sendRREF(h.freqOf(dataref), dataref.id, dataref.name); err != nil {
				slog.Error("error sending RREF", "dataref", dataref, "err", err)
			}
		}

	}()

	heard := time.Now() // the last packet from X-Plane itself
	for {
		buffer := make([]byte, 2048) // RREF replies carry up to 183 values (1469 bytes)
		// UDP has no disconnect: X-Plane sends RREF and DATA many times a
		// second, even when paused, so silence from X-Plane means it has
		// quit. Packets from elsewhere don't count: fshub's EFB output
		// broadcasts DATA to this port for ever.
		h.conn.SetReadDeadline(heard.Add(silenceTimeout))
		n, addr, err := h.conn.ReadFrom(buffer)
		if err != nil {
			if h.shutdown {
				return nil
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return fmt.Errorf("xplane: no data for %v: %w", silenceTimeout, ErrNotRunning)
			}
			return err
		}
		if n < 5 {
			slog.Info("received invalid packet", "from", addr, "packet", buffer)
			continue
		}
		switch {
		case bytes.Equal(buffer[:4], xplaneDATA[:4]):
			if h.dataFromXPlane(addr) {
				heard = time.Now()
				h.processDATA(buffer[:n])
			}
		case bytes.Equal(buffer[:4], xplaneRREF[:4]):
			if h.fromXPlane(addr, buffer[:n]) {
				heard = time.Now()
				h.processRREF(buffer[:n])
			}
		default:
			slog.Info("received unknown packet", "from", addr, "len", n, "packet", buffer[:n])
		}
	}
}

// CoreSampleTime implements fs.SampleTimer: when the last DATA packet
// (attitude, speeds, position) arrived.
func (h *XPlane12) CoreSampleTime() time.Time {
	if ms := h.coreAt.Load(); ms != 0 {
		return time.UnixMilli(ms)
	}
	return time.Time{}
}

func (h *XPlane12) processDATA(b []byte) {
	h.coreAt.Store(time.Now().UnixMilli())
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
			// magnetic variation, east positive as fshub uses it: from X-Plane's
			// own true and magnetic headings. The packet's variation field is
			// west positive (it read -12.8 at Sydney, 12.8°E), and taken as it
			// was it put every magnetic course 25° out (live run, 2026-11-26).
			h.coreInstruments.MagneticVariation = xplaneMagVar(h.coreInstruments.HeadingIndicatorTrue, h.coreInstruments.HeadingIndicator)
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
}

func xplaneFuelFlowGauge(kgPerSec float64) float64 {
	const maxGPH = 20.0
	const kgPerGal = 2.72
	gph := kgPerSec * 3600 / kgPerGal
	if gph < 0 {
		return 0
	}
	if gph > maxGPH {
		return 1
	}
	return gph / maxGPH
}

func (h *XPlane12) processRREF(b []byte) {
	b = b[5:]
	n := len(b) / 8
	prevFlightPlan := h.gpsFlightPlan
	radioChanged := false

	for i := 0; i < n; i++ {
		id := int32(simconnect.ToUint32(b[i*8:]))
		value := math.Float32frombits(simconnect.ToUint32(b[i*8+4:]))
		if h.controlsValue(id, value) || h.engineValue(id, value) || h.apValue(id, value) || h.failureValue(id, value) || h.pausedValue(id, value) || h.audioValue(id, value) {
			continue
		}
		if h.watched(id, value) {
			continue // an aircraft profile's dataref (datarefio.go)
		}

		switch id {
		case varNumEngines.id:
			h.aircraft.NumberofEngines = int(value)
		case varAircraftFlapsPos.id:
			h.aircraft.NumberFlapPositions = int(value)
		case varAircraftRadioCom1.id:
			v := xplaneComFreq(value)
			if h.aircraftRadio.Com1ActiveFreq != v {
				h.aircraftRadio.Com1ActiveFreq = v
				radioChanged = true
			}
		case varAircraftRadioCom2.id:
			v := xplaneComFreq(value)
			if h.aircraftRadio.Com2ActiveFreq != v {
				h.aircraftRadio.Com2ActiveFreq = v
				radioChanged = true
			}
		case varAircraftRadioNav1.id:
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			if h.aircraftRadio.Nav1ActiveFreq != v {
				h.aircraftRadio.Nav1ActiveFreq = v
				radioChanged = true
			}
		case varAircraftRadioNav2.id:
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			if h.aircraftRadio.Nav2ActiveFreq != v {
				h.aircraftRadio.Nav2ActiveFreq = v
				radioChanged = true
			}
		case varAircraftRadioCom1Standby.id:
			v := xplaneComFreq(value)
			if h.aircraftRadio.Com1StandbyFreq != v {
				h.aircraftRadio.Com1StandbyFreq = v
				radioChanged = true
			}
		case varAircraftRadioCom2Standby.id:
			v := xplaneComFreq(value)
			if h.aircraftRadio.Com2StandbyFreq != v {
				h.aircraftRadio.Com2StandbyFreq = v
				radioChanged = true
			}
		case varAircraftRadioNav1Standby.id:
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			if h.aircraftRadio.Nav1StandbyFreq != v {
				h.aircraftRadio.Nav1StandbyFreq = v
				radioChanged = true
			}
		case varAircraftRadioNav2Standby.id:
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			if h.aircraftRadio.Nav2StandbyFreq != v {
				h.aircraftRadio.Nav2StandbyFreq = v
				radioChanged = true
			}
		case varVVI.id:
			h.rref.vvi = value
			h.coreInstruments.VSI = float64(value)
		case varSlipDeg.id:
			h.rref.slipDeg = value
			h.coreInstruments.TurnCoordinator = xpBallSign * float64(value) // ball right positive
		case varTurnRateDeg.id:
			h.rref.turnRateDeg = value
			h.coreInstruments.TurnRate = float64(value) * math.Pi / 180 / 6
		case varBaroInHg.id:
			h.rref.baroInHg = value
			h.coreInstruments.BaroSettingMB = uint32(value * 33.8638866667)
		case varGroundTrack.id:
			h.rref.groundTrack = value
		case varGroundSpeed.id:
			h.rref.groundSpeedMS = value
			h.rref.haveGroundSpeed = true
		case varOnGround.id:
			h.onGround = value >= 1
		case varZuluTime.id:
			h.rref.zuluTime = value
			h.weather.ZuluTimeSec = int32(value)
		case varOAT.id:
			h.rref.oat = value
			h.weather.OutsideAirTemperature = int32(value)
		case varWindSpeedKts.id:
			h.rref.windSpeedKts = value
			h.weather.WindSpeed = int32(value)
		case varWindDirDeg.id:
			h.rref.windDirDeg = value
			h.weather.WindDirection = int32(value)
		case varEngineRPM.id:
			h.rref.engineRPM = value
			h.engines[0].RPM = uint32(value)
		case varEngineOilPress.id:
			h.rref.engineOilPress = value
			h.engines[0].OilPressure = float64(value)
		case varEngineOilTemp.id:
			h.rref.engineOilTemp = value
			h.engines[0].OilTemperature = float64(value)
		case varEngineFuelFlow.id:
			h.rref.engineFuelFlow = value
			h.engines[0].FuelFlow = xplaneFuelFlowGauge(float64(value))
			h.engines[0].FuelFlowGPH = float64(value) * 3600 / avgasKgPerGal
		case varEngineEGT.id:
			h.rref.engineEGT = value
			h.engines[0].EGT = float64(value)
		case varEngineVacuum.id:
			h.rref.engineVacuum = value
			// fs.Engine.Vacuum is a 0..1 gauge position over 0 to 8 inHg,
			// as the MSFS side sends it; the dataref is in inHg
			h.engines[0].Vacuum = math.Max(0, math.Min(1, float64(value)/8))
		case varAPMode.id:
			h.rref.apMode = value
		case varAPHeadingMode.id:
			h.rref.apHeadingMode = value
		case varAPAltitudeMode.id:
			h.rref.apAltitudeMode = value
		case varAPHeadingHoldStatus.id:
			h.rref.apHdgHoldStat = value
		case varAPAltHoldStatus.id:
			h.rref.apAltHoldStat = value
		case varAPHeadingDial.id:
			h.rref.apHeadingDial = value
		case varAPAltitudeDial.id:
			h.rref.apAltitudeDial = value
		case varAPAltitudeHoldFt.id:
			h.rref.apAltitudeHoldFt = value
		case varAPAltHoldIsAltSel.id:
			h.rref.apAltHoldIsAltSel = value
		case varAPVVIDial.id:
			h.rref.apVVIDial = value
		case varAPApproachStatus.id:
			h.rref.apApproachStatus = value
		case varHSISelector.id:
			h.rref.hsiSelector = value
		case varHSIHdefDots.id:
			h.rref.hsiHdefDots = value
		case varGPSHdefDots.id:
			h.rref.gpsHdefDots = value
		case varNav1HdefDots.id:
			h.rref.nav1HdefDots = value
		case varNav2HdefDots.id:
			h.rref.nav2HdefDots = value
		case varNav1Course.id:
			h.rref.nav1Course = value
		case varNav2Course.id:
			h.rref.nav2Course = value
		case varGPSCourse.id:
			h.rref.gpsCourse = value
		case varGPSRelativeHeading.id:
			h.rref.gpsRelativeHeading = value
		case varGPSSequencing.id:
			h.rref.gpsSequencing = value
		case varGPSBearing.id:
			h.rref.gpsBearing = value
		case varGPSDistance.id:
			h.rref.gpsDistance = value
		case varGPSXtk.id:
			h.rref.gpsXtk = value
		case varDestinationIndex.id:
			h.rref.destinationIndex = value
		case varTransponderCode.id:
			h.rref.transponderCode = value
			h.aircraftRadio.Transponder = formatTransponderCode(int(value))
			radioChanged = true
		case varTransponderMode.id:
			h.rref.transponderMode = value
			h.aircraftRadio.TransponderState = xplaneTransponderMode(int(value))
			radioChanged = true
		case varGPSVdefDots.id:
			h.rref.gpsVdefDots = value
		case varNav1VdefDots.id:
			h.rref.navVdefDots[0] = value
		case varNav1ToFrom.id:
			h.rref.navToFrom[0] = value
		case varNav2ToFrom.id:
			h.rref.navToFrom[1] = value
		case varNav2VdefDots.id:
			h.rref.navVdefDots[1] = value
		case varNav1Bearing.id:
			h.rref.navBearing[0] = value
		case varNav2Bearing.id:
			h.rref.navBearing[1] = value
		case varNav1DMEDistance.id:
			h.rref.navDMEDist[0] = value
		case varNav2DMEDistance.id:
			h.rref.navDMEDist[1] = value
		case varNav1HasDME.id:
			h.rref.navHasDME[0] = value
		case varNav2HasDME.id:
			h.rref.navHasDME[1] = value
		case varNav1Horizontal.id:
			h.rref.navHorizontal[0] = value
		case varNav2Horizontal.id:
			h.rref.navHorizontal[1] = value
		case varNav1Vertical.id:
			h.rref.navVertical[0] = value
		case varNav2Vertical.id:
			h.rref.navVertical[1] = value
		default:
			if h.trafficRREF(id, value) {
				break
			}
			if r, c, ok := navIDChar(id); ok {
				h.rref.navID[r][c] = byte(value)
				break
			}
			if c, ok := titleChar(id); ok {
				h.rref.title[c] = byte(value)
				h.aircraft.Title = xplaneTitle(h.rref.title)
				break
			}
			slog.Debug("received unknown RREF packet", "id", id, "value", value)
		}
	}

	hw, xw := fs.CalculateCrosswindComponent(float64(h.weather.WindSpeed), float64(h.weather.WindDirection), h.coreInstruments.HeadingIndicator)
	h.weather.WindNorthSouthSpeed, h.weather.WindEastWestSpeed = int32(hw), int32(xw)
	h.rebuildAutopilot()
	h.rebuildNavigation()
	fp := h.rebuildFlightPlan()
	if flightPlanChanged(prevFlightPlan, fp) {
		h.gpsFlightPlan = fp
	}

	if radioChanged {
		h.aircraftRadio.ComName = h.ActiveRadio.Name
		h.aircraftRadio.NavName = h.radioNavSelected.Name
	}
}

func (h *XPlane12) rebuildAutopilot() {
	r := h.rref
	altTarget := uint32(r.apAltitudeDial)
	altHold := altTarget
	if r.apAltHoldStat >= 1 && r.apAltitudeHoldFt > 0 {
		altHold = uint32(r.apAltitudeHoldFt)
	}
	// X-Plane *_status / *_mode convention: 1 = armed, 2 = engaged.
	hdgEngaged := r.apHeadingMode == 1 || r.apHeadingMode == 14 || r.apHdgHoldStat == 2
	navEngaged := r.apHeadingMode == 2 || r.apHeadingMode == 13
	altEngaged := r.apAltHoldStat >= 1 || r.apAltitudeMode == 6
	vsEngaged := r.apAltitudeMode == 4
	flcEngaged := r.apAltitudeMode == 5
	aprEngaged := r.apApproachStatus == 2
	h.autopilot = fs.Autopilot{
		Master:           r.apMode >= 2,
		HeadingHold:      hdgEngaged,
		AltitudeHold:     altEngaged,
		VsHold:           vsEngaged,
		FLC:              flcEngaged,
		NavHold:          navEngaged,
		ApproachHold:     aprEngaged,
		HeadingLock:      uint32(r.apHeadingDial),
		AltitudeLock:     altHold,
		AltitudeTarget:   altTarget,
		VerticalHoldLock: int32(r.apVVIDial),
		// Armed = status==1 and not yet engaged.
		HeadingArm:  r.apHdgHoldStat == 1 && !hdgEngaged,
		NavArm:      r.apHeadingMode == 0 && r.apHdgHoldStat == 1 && !navEngaged,
		ApproachArm: r.apApproachStatus == 1 && !aprEngaged,
		AltitudeArm: r.apAltHoldStat == 0 && r.apAltHoldIsAltSel == 1 && !altEngaged,
		VSArm:       r.apAltitudeMode == 0 && r.apAltHoldIsAltSel == 1 && !vsEngaged,
		FLCArm:      false, // X-Plane has no distinct FLC armed dataref
		// engine.go
		AirspeedTarget: float64(h.apExtra.airspeedDial),
		FDActive:       h.apExtra.fdMode >= 1,
		FDPitch:        float64(h.apExtra.fdPitch),
		FDBank:         float64(h.apExtra.fdRoll),
	}
}

func xplaneDotsToNeedle(dots float32) int32 {
	const fullScaleDots = 2.5
	if dots > fullScaleDots {
		dots = fullScaleDots
	}
	if dots < -fullScaleDots {
		dots = -fullScaleDots
	}
	return int32(dots / fullScaleDots * 127)
}

// xplaneMagVar is the magnetic variation, east positive, from a true and a
// magnetic heading.
func xplaneMagVar(headingTrue, headingMag float64) float64 {
	return math.Mod(headingTrue-headingMag+540, 360) - 180
}

func xplaneTrueToMag(track, magVar float64) float64 {
	deg := track - magVar
	for deg < 0 {
		deg += 360
	}
	for deg >= 360 {
		deg -= 360
	}
	return deg
}

func xplaneMagDeg(deg float64) float64 {
	for deg < 0 {
		deg += 360
	}
	for deg >= 360 {
		deg -= 360
	}
	return deg
}

func (h *XPlane12) rebuildNavigation() {
	r := h.rref
	n := fs.Navigation{
		CdiNeedle:       xplaneDotsToNeedle(r.hsiHdefDots),
		CdiValid:        true,
		BearingMag:      float64(r.gpsBearing),
		BearingValid:    r.gpsBearing > 0,
		DistanceNM:      float64(r.gpsDistance), // gps_dme_dist_m is in NM despite its name (DataRefs.txt)
		CrossTrackM:     float64(r.gpsXtk) * 1852,
		GroundTrackMag:  xplaneTrueToMag(h.trackTrue(), h.coreInstruments.MagneticVariation),
		GlideslopeDev:   xplaneDotsToNeedle(r.gpsVdefDots),
		GlideslopeValid: math.Abs(float64(r.gpsVdefDots)) <= 2.5,
		// no FlightPhase: X-Plane has no dataref for the GPS approach phase
	}
	switch int(r.hsiSelector) {
	case 2, 3:
		n.Source = "GPS"
		n.CdiNeedle = xplaneDotsToNeedle(r.gpsHdefDots)
		if int(r.gpsSequencing) == 1 {
			n.ObsActive = true
			n.ObsCourseMag = float64(r.gpsCourse)
			n.DesiredTrackMag = float64(r.gpsCourse)
		} else {
			n.DesiredTrackMag = xplaneMagDeg(h.coreInstruments.HeadingIndicator + float64(r.gpsRelativeHeading))
		}
	case 1:
		h.navRadio(&n, 1, r.nav2HdefDots, r.nav2Course)
	default:
		h.navRadio(&n, 0, r.nav1HdefDots, r.nav1Course)
	}
	h.navigation = n
}

// navRadio fills n from NAV1 (radio 0) or NAV2 (radio 1) when that radio
// drives the HSI: its own CDI, course, TO/FROM, glideslope, bearing, DME and
// station ident, not the GPS values.
func (h *XPlane12) navRadio(n *fs.Navigation, radio int, hdefDots, course float32) {
	r := h.rref
	n.Source = fmt.Sprintf("VOR%d", radio+1)
	n.CdiNeedle = xplaneDotsToNeedle(hdefDots)
	n.CdiValid = r.navHorizontal[radio] >= 1 && r.navToFrom[radio] != 0
	n.ObsCourseMag = float64(course)
	n.DesiredTrackMag = float64(course)
	n.ToFrom = xplaneToFrom(int(r.navToFrom[radio]))
	n.GlideslopeDev = xplaneDotsToNeedle(r.navVdefDots[radio])
	n.GlideslopeValid = r.navVertical[radio] >= 1
	n.BearingMag = float64(r.navBearing[radio])
	n.BearingValid = n.CdiValid
	n.DistanceNM = 0
	if r.navHasDME[radio] >= 1 {
		n.DistanceNM = float64(r.navDMEDist[radio])
	}
	n.CrossTrackM = 0
	n.StationIdent = xplaneNavID(r.navID[radio])
}

// xplaneComFreq formats a COM frequency in kHz (the _833 datarefs) in MHz:
// two decimals as MSFS reports them ("118.30"), three for a 25 or 8.33 kHz
// channel that needs it ("118.305").
func xplaneComFreq(kHz float32) string {
	k := int(math.Round(float64(kHz)))
	if k%10 == 0 {
		return strconv.FormatFloat(float64(k)/1000, 'f', 2, 64)
	}
	return strconv.FormatFloat(float64(k)/1000, 'f', 3, 64)
}

// xplaneNavID is a nav ident from its dataref bytes (NUL terminated).
func xplaneNavID(b [navIDLen]byte) string {
	if i := bytes.IndexByte(b[:], 0); i >= 0 {
		return string(b[:i])
	}
	return string(b[:])
}

// xplaneTitle is the aircraft name from its dataref bytes: up to the first
// NUL, without trailing spaces.
func xplaneTitle(b [titleLen]byte) string {
	s := b[:]
	if i := bytes.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	return string(bytes.TrimRight(s, " "))
}

func xplaneToFrom(v int) string {
	switch v {
	case 1:
		return "TO"
	case 2:
		return "FROM"
	default:
		return ""
	}
}

func xplaneFlightPhase(phase int) string {
	switch phase {
	case 1:
		return "ENR"
	case 2:
		return "TERM"
	case 3, 4:
		return "APR"
	default:
		return ""
	}
}
