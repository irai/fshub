package msfs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

const ms2020AxisResolution = 16384 // 14 bits

var (
	ErrSimconnect                = fmt.Errorf("simconnect error")
	ErrFlightSimulatorTerminated = fmt.Errorf("flight simulator terminated")
)

var _ fs.FlightSimulatorInterface = &FS2020{}

// FS2020 implements the FlightSimulatorInterface for Microsoft Flight Simulator 2020 using SimConnect.
type FS2020 struct {
	simConnect            *simconnect.Handler
	fsVersion             string
	txErrorCount          int
	shutdown              bool
	simEvents             map[string]*simEvent
	packets               packetLog     // what each recent packet was, for exceptions
	gpsDrivesNav1         atomic.Bool   // GPS DRIVES NAV1, read by setGPSDrivesNav1
	radioComSelected      msfs2020Radio // G1000 digital selection of com1 or com2
	radioCom1             msfs2020Radio
	radioCom2             msfs2020Radio
	radioNavSelected      msfs2020Radio // G1000 digital selection of nav1 or nav2
	radioNav1             msfs2020Radio
	radioNav2             msfs2020Radio
	loadedFlightName      string // sim flight file name (MainMenu detection)
	running               bool
	paused                atomic.Bool // the Pause system event
	notification          *fs.Notification
	coreInstrumentsVarsId uint32
	aircraftVarsID        uint32
	landingGearVarsID     uint32
	autopilotVarsID       uint32
	radioVarsID           uint32
	transponderStateVarID uint32 // single var to setup transponder state
	weatherVarsID         uint32
	navigationVarsID      uint32
	engineVarsID          uint32
	flightPlanVarsID      uint32
	engineGroupID         uint32 // engine event group id
	lightsGroupID         uint32 // lights event group id
	autopilotGroupID      uint32 // ap event group id
	radioGroupID          uint32 // radio event group id
	fuelGroupID           uint32 // fuel event group id
	flightControlGroupID  uint32 // flight control event group id
	miscGroupID           uint32 // misc event group id
	aircraft              fs.AircraftDefinition
	coreInstruments       fs.CoreInstruments
	flight                fs.Flight
	aircraftLandingGear   fs.LandingGear
	aircraftAutopilot     fs.Autopilot
	aircraftEngines       [4]fs.Engine
	aircraftRadio         fs.Radio
	navigationRaw         navigationRaw
	navigation            fs.Navigation
	gpsFlightPlan         fs.FlightPlan
	weather               fs.Weather

	// external GPS output (gpsout.go)
	gpsOutVarsID     uint32
	gpsOverrideVarID uint32
	gpsOverride      bool
	flightSeq        atomic.Uint64 // incremented on SimStart (fs.FlightSessioner)
	aircraftTitle    atomic.Value  // string
	groundVel        atomic.Value  // groundVelocity (fs.GroundVelocityReporter)
	gpsLeg           atomic.Value  // fs.GPSLeg (fs.GPSLegReporter)
	airframe         atomic.Value  // fs.Airframe (fs.AirframeReporter)
	gpsLegVarsID     uint32
	gpsOverrideOn    atomic.Bool // gpsOverride, readable from other goroutines

	fac     facilities   // airport facility requests (facilities.go)
	efb     efbBridge    // EFB route sync through the fshub bridge (efbroute.go)
	calc    calcState    // calculator code through the fshub bridge (calc.go)
	traffic trafficState // AI and multiplayer aircraft (traffic.go)

	instructor instructorState // repositioning and failures (instructor.go)
	ctl        controlsState   // fshub's autopilot servos (controls.go)

	groupCount [numGroups]atomic.Uint64 // data updates per group (LinkStats)
	changes    atomic.Uint64            // every data update (fs.ChangeCounter)
	coreAt     atomic.Int64             // Unix ms of the last core update (fs.SampleTimer)
	demand     demandState              // rate of each data group (demand.go)
}

type msfs2020Radio struct {
	Name     string
	wholeInc *simEvent
	wholeDec *simEvent
	fracInc  *simEvent
	fracDec  *simEvent
	swap     *simEvent
}

// openTimeout bounds the wait for MSFS to answer Open. MSFS accepts the
// TCP connection while it is still loading but answers only once it is up,
// which can take minutes; the caller retries, so a connect never blocks
// the gateway election for long.
const openTimeout = 10 * time.Second

// NewFS2020 connects to MSFS 2020 or 2024 on this host. It fails fast when
// MSFS is not running and within openTimeout when it is still loading.
func NewFS2020() (*FS2020, error) {
	var err error
	h := &FS2020{simEvents: make(map[string]*simEvent)}
	if h.simConnect, err = simconnect.Open("fshub", simconnect.DefaultAddr); err != nil {
		return nil, err
	}

	b := make([]byte, 1024*4)
	h.simConnect.SetReadDeadline(time.Now().Add(openTimeout))
	msg, err := h.simConnect.GetNextDispatch(b)
	if err != nil {
		h.simConnect.Close()
		return nil, fmt.Errorf("msfs: waiting for simconnect open: %w", err)
	}
	h.simConnect.SetReadDeadline(time.Time{})

	if msg.Type() != simconnect.RECV_OPEN {
		h.simConnect.Close()
		return nil, errors.New("msfs: unexpected message type")
	}
	data := msg.ToRecvOpen()
	slog.Debug("recv_id_open from simconnect", "data", data)
	h.fsVersion = data.Version()

	if err := h.setupVars(); err != nil {
		h.Close()
		return nil, err
	}

	if err := h.setupEvents(); err != nil {
		h.Close()
		return nil, err
	}

	h.notification = fs.NewNotification()

	// optional: works only with the fshub-bridge package installed in MSFS 2024
	if err := h.setupBridge(); err != nil {
		slog.Warn("msfs: fshub bridge setup failed", "error", err)
	}

	return h, nil
}

func (s *FS2020) Close() error {
	s.shutdown = true
	s.stopBridge()
	time.Sleep(500 * time.Millisecond)
	return s.simConnect.Close()
}

func (h *FS2020) Name() string {
	return h.fsVersion
}

func (h *FS2020) GetCoreInstruments() fs.CoreInstruments {
	return h.coreInstruments
}
func (h *FS2020) GetFlight() fs.Flight {
	return h.flight
}

func (h *FS2020) GetLandingGear() fs.LandingGear {
	return h.aircraftLandingGear
}

// Airframe implements fs.AirframeReporter: fuel, electrics and load
// factor from the engine data block.
func (h *FS2020) Airframe() (fs.Airframe, bool) {
	a, ok := h.airframe.Load().(fs.Airframe)
	return a, ok
}

func (h *FS2020) GetEngines() []fs.Engine {
	engines := make([]fs.Engine, h.aircraft.NumberofEngines)
	copy(engines, h.aircraftEngines[:h.aircraft.NumberofEngines])
	return engines
}

func (h *FS2020) GetAutopilot() fs.Autopilot {
	return h.aircraftAutopilot
}
func (h *FS2020) GetRadio() fs.Radio {
	return h.aircraftRadio
}

// FlightSession implements fs.FlightSessioner.
func (h *FS2020) FlightSession() (uint64, string) {
	title, _ := h.aircraftTitle.Load().(string)
	return h.flightSeq.Load(), title
}

// GroundVelocity implements fs.GroundVelocityReporter.
func (h *FS2020) GroundVelocity() (gsKt, trackTrue float64, ok bool) {
	g, ok := h.groundVel.Load().(groundVelocity)
	return g.gsKt, g.trackTrue, ok
}

func (h *FS2020) GetNavigation() fs.Navigation {
	return h.navigation
}

func (h *FS2020) GetFlightPlan() fs.FlightPlan {
	return h.gpsFlightPlan
}

func (h *FS2020) GetWeather() fs.Weather {
	return h.weather
}

func (h *FS2020) RegisterNotification(id string, notification string, f func() error) error {
	return h.notification.Register(id, notification, f)
}

func (h *FS2020) IsFlying() bool {
	// Flightsimulator automatically start a demo flight plan during the main menu screen.
	// ignore it.
	if h.loadedFlightName == "" || strings.Contains(h.loadedFlightName, "MainMenu.FLT") {
		return false
	}
	return h.running && !h.paused.Load()
}

// setAircraft is a utility functino to fix incorrect variables in the simulator.
func (h *FS2020) setAircraft(aircraft fs.AircraftDefinition) {
	h.aircraft = aircraft
	h.aircraftTitle.Store(aircraft.Title)
	switch {
	case h.fsVersion == "FS2024":
		h.aircraft.NewFuelSystem = true
	}
}

func (h *FS2020) FSSet(variable fs.Variable, index uint32, value float32) error {
	return fs2020Actions[variable.ID].set(h, index, value)
}

func (h *FS2020) FSSetString(variable fs.Variable, index uint32, value string) error {
	return fs2020Actions[variable.ID].setString(h, index, value)
}

func (h *FS2020) FSInc(variable fs.Variable, index uint32, value float32) error {
	return fs2020Actions[variable.ID].inc(h, index, value)
}

func (s *FS2020) transmitClientEvent(event *simEvent, value uint32) error {
	// slog.Debug("TransmitClientEvent called", "name", event.Name, "id", event.DefineID)
	err := s.simConnect.TransmitClientEvent(uint32(simconnect.OBJECT_ID_USER), uint32(event.DefineID), value, simconnect.GROUP_PRIORITY_HIGHEST, simconnect.EVENT_FLAG_GROUPID_IS_PRIORITY)
	if err != nil {
		err = errors.Join(ErrSimconnect, err)
		s.txErrorCount++
		slog.Error("TransmitClientEvent error", "error", err)
		return err
	}
	s.sent("transmit " + event.Name)
	return nil
}

// packetLog remembers what the last packets sent to SimConnect were, so an
// exception, which only carries the packet id, can name the event or
// simulation variable it refers to.
type packetLog struct {
	mu   sync.Mutex
	id   [512]uint32
	what [512]string
}

// sent notes what the packet just sent was.
func (s *FS2020) sent(what string) {
	id := s.simConnect.GetLastSentPacketID()
	s.packets.mu.Lock()
	s.packets.id[id%512], s.packets.what[id%512] = id, what
	s.packets.mu.Unlock()
}

// packetName returns what packet id was, if it is still remembered.
func (s *FS2020) packetName(id uint32) string {
	s.packets.mu.Lock()
	defer s.packets.mu.Unlock()
	if s.packets.id[id%512] == id {
		return s.packets.what[id%512]
	}
	return ""
}

// exceptionNames names the SimConnect exceptions seen in practice
// (SIMCONNECT_EXCEPTION in the SDK).
var exceptionNames = map[uint32]string{
	1: "error", 2: "size mismatch", 3: "unrecognized id", 7: "name unrecognized",
	12: "too many requests", 20: "data error", 25: "illegal operation", 32: "already created",
}

func (s *FS2020) transmitClientEventEx1(event *simEvent, value1, value2, value3, value4, value5 uint32) error {
	// slog.Debug("TransmitClientEventEx1 called", "name", event.Name, "id", event.DefineID)
	err := s.simConnect.TransmitClientEventEx1(uint32(simconnect.OBJECT_ID_USER), uint32(event.DefineID), simconnect.GROUP_PRIORITY_HIGHEST, simconnect.EVENT_FLAG_GROUPID_IS_PRIORITY, value1, value2, value3, value4, value5)
	if err != nil {
		err = errors.Join(ErrSimconnect, err)
		s.txErrorCount++
		slog.Error("TransmitClientEventEx1 error", "error", err)
	}
	return err
}

func (s *FS2020) setClientData(id uint32, value uint32) error {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, value)
	err := s.simConnect.SetDataOnSimObject(id, simconnect.OBJECT_ID_USER, 0, 1, 4, buf)
	if err != nil {
		err = errors.Join(ErrSimconnect, err)
		s.txErrorCount++
		slog.Error("SetDataOnSimObject error", "error", err)
	}
	return err
}

func (s *FS2020) ListenAndServe() error {

	s.startDemand()

	stopTraffic := make(chan struct{})
	defer close(stopTraffic)
	go s.requestTraffic(stopTraffic)

	flpReqID := s.simConnect.NewRequestID()
	s.simConnect.RequestSystemState(flpReqID, "FlightLoaded")

	b := make([]byte, 1024*10)

	// loop forever processing messages from the server
	for {
		msg, err := s.simConnect.GetNextDispatch(b)
		if err != nil {
			if s.shutdown {
				return nil
			}
			slog.Error("GetNextDispatch error", "error", err)
			return err
		}
		if s.txErrorCount > 10 {
			slog.Error("too many simconnect errors, exiting")
			return errors.Join(ErrSimconnect, errors.New("too many tx errors"))
		}

		switch msg.Type() {
		case simconnect.RECV_OPEN:
			data := msg.ToRecvOpen()
			slog.Debug("recv_id_open from simconnect", "data", data)

		case simconnect.RECV_QUIT:
			slog.Debug("Flight Simulator terminated")
			return ErrFlightSimulatorTerminated

		case simconnect.RECV_EXCEPTION:
			excp := msg.ToRecvException()
			if !s.facilityException(excp) && !s.bridgeException(excp) {
				slog.Error("msfs: simconnect exception", "exception", exceptionNames[excp.Exception], "code", excp.Exception,
					"packet", s.packetName(excp.SendID), "parameter", excp.Index, "sendID", excp.SendID)
			}

		case simconnect.RECV_FACILITY_DATA:
			s.facilityData(msg)

		case simconnect.RECV_FACILITY_DATA_END:
			s.facilityDataEnd(msg)

		case simconnect.RECV_EVENT:
			s.processEvent(msg)

		case simconnect.RECV_EVENT_EX1:
			evt, _ := msg.ToRecvEvent()
			e := s.getSimEventById(evt.EventID)
			if e == nil {
				slog.Error("received unknown event ex1", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
				continue // not a reason to drop the connection
			}
			slog.Debug("received event ex1", "name", e.Name, "data", evt.Data, "group", evt.GroupID, "data", evt.Data)

		case simconnect.RECV_SIMOBJECT_DATA_BYTYPE:
			s.processData(msg)

		case simconnect.RECV_SIMOBJECT_DATA:
			s.processData(msg)

		case simconnect.RECV_CLIENT_DATA:
			if !s.bridgeClientData(msg) {
				slog.Debug("unexpected client data", "msg", msg.Type())
			}

		case simconnect.RECV_SYSTEM_STATE:
			// at the moment we only request the flight plan
			// the first time we start
			_, data := msg.ToRecvEvent()
			s.loadedFlightName = simconnect.ToString(data)
			slog.Debug("Flight loaded", "name", s.loadedFlightName)

		case simconnect.RECV_EVENT_FILENAME:
			// this occurs when the flight plan changes after initial start
			_, data := msg.ToRecvEvent()
			s.loadedFlightName = simconnect.ToString(data)
			slog.Debug("Flight loaded", "name", s.loadedFlightName)

		default:
			slog.Error("GetNextDispatch unexpected msg", "msg", msg.Type(), "msg", msg)
		}
	}

}

func (s *FS2020) processEvent(msg simconnect.Message) error {
	evt, _ := msg.ToRecvEvent()

	e := s.getSimEventById(evt.EventID)
	if e == nil {
		slog.Error("received unknown event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
		return nil
	}

	switch evt.GroupID {
	case s.autopilotGroupID:
		slog.Debug("received autopilot event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.fuelGroupID:
		slog.Debug("received fuel event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.radioGroupID:
		slog.Debug("received radio event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.flightControlGroupID:
		slog.Debug("received flight control event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.lightsGroupID:
		slog.Debug("received lights event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.miscGroupID:
		slog.Debug("received misc event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil
	}

	switch e.Name {
	case "SimStart":
		slog.Debug("Flight started")
		s.running = true
		s.flightSeq.Add(1)
		s.flight.OriginLatitude = 0
		s.flight.OriginLongitude = 0

	case "SimStop":
		slog.Debug("Flight stopped")
		s.running = false

	case "Pause":
		if evt.Data == 1 {
			slog.Debug("Flight paused")
			s.paused.Store(true)
		} else {
			slog.Debug("Flight unpaused")
			s.running = true
			s.paused.Store(false)
		}

	default:
		slog.Error("received unexpected event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
	}
	return nil
}

// LinkStats implements fs.LinkStatsReporter.
func (h *FS2020) LinkStats() fs.LinkStats {
	rm, rb, tm, tb := h.simConnect.Counts()
	st := fs.LinkStats{RxMsgs: rm, RxBytes: rb, TxMsgs: tm, TxBytes: tb, Groups: map[string]uint64{}}
	for i := range h.groupCount {
		if n := h.groupCount[i].Load(); n > 0 {
			st.Groups[groupNames[i]] = n
		}
	}
	if n := h.ctl.count.Load(); n > 0 {
		st.Groups["controls"] = n // the servos' data block (controls.go)
	}
	return st
}

// Data groups, for LinkStats.
const (
	groupCore = iota
	groupAircraft
	groupEngine
	groupRadio
	groupAutopilot
	groupGear
	groupWeather
	groupNavigation
	groupFlightPlan
	groupGPSLeg
	groupTraffic
	numGroups
)

var groupNames = [numGroups]string{fs.GroupCore, fs.GroupAircraft, fs.GroupEngine, fs.GroupRadio, fs.GroupAutopilot,
	fs.GroupGear, fs.GroupWeather, fs.GroupNavigation, fs.GroupFlightPlan, fs.GroupGPSLeg, fs.GroupTraffic}

// group returns the data group of a define id, or -1.
func (s *FS2020) group(defineID uint32) int {
	switch defineID {
	case s.coreInstrumentsVarsId:
		return groupCore
	case s.aircraftVarsID:
		return groupAircraft
	case s.engineVarsID:
		return groupEngine
	case s.radioVarsID:
		return groupRadio
	case s.autopilotVarsID:
		return groupAutopilot
	case s.landingGearVarsID:
		return groupGear
	case s.weatherVarsID:
		return groupWeather
	case s.navigationVarsID:
		return groupNavigation
	case s.flightPlanVarsID:
		return groupFlightPlan
	case s.gpsLegVarsID:
		return groupGPSLeg
	case s.traffic.defineID:
		return groupTraffic
	}
	return -1
}

func (s *FS2020) processData(msg simconnect.Message) error {
	obj, data := msg.ToRecvSimObjectData()
	if s.ctl.defineID != 0 && obj.DefineID == s.ctl.defineID {
		// every frame while the servos fly: not a change (controls.go)
		s.controlsData(data)
		return nil
	}
	if g := s.group(obj.DefineID); g >= 0 {
		s.groupCount[g].Add(1)
	}
	s.changes.Add(1)

	switch obj.DefineID {
	case s.traffic.defineID:
		s.trafficData(obj, data, s.coreInstruments)

	case s.gpsLegVarsID:
		s.gpsLeg.Store(varsToGPSLeg(data))

	case s.coreInstrumentsVarsId:
		s.coreAt.Store(time.Now().UnixMilli())
		previous := s.coreInstruments
		s.coreInstruments = s.varsToCoreInstruments(data)
		prev, _ := s.groundVel.Load().(groundVelocity)
		if g, ok := varsToGroundVelocity(data, prev); ok {
			s.groundVel.Store(g)
		}

		// ignore updates if the aircraft is not flying
		if s.IsFlying() && previous != s.coreInstruments {
			slog.Debug("updated core instruments", "instruments", s.coreInstruments)
			s.notification.Notify(fs.NotificationCoreInstruments)
		}

	case s.engineVarsID:
		previous := s.aircraftEngines
		s.aircraftEngines = s.varsToEngines(data)
		if a, ok := varsToAirframe(data); ok {
			s.airframe.Store(a)
		}
		if previous != s.aircraftEngines {
			s.notification.Notify(fs.NotificationEngine)
		}

	case s.autopilotVarsID:
		previous := s.aircraftAutopilot
		s.aircraftAutopilot = s.varsToAutopilot(data)
		if previous != s.aircraftAutopilot {
			slog.Debug("updated autopilot", "autopilot", s.aircraftAutopilot)
			s.notification.Notify(fs.NotificationAutoPilot)
		}

	case s.aircraftVarsID:
		data := s.varsToAircraftDefinition(data) // override data
		previous := s.aircraft
		s.setAircraft(data)
		if previous != s.aircraft {
			slog.Debug("updated aircraft", "aircraft", s.aircraft)
			s.notification.Notify(fs.NotificationAircraft)
		}

	case s.landingGearVarsID:
		previous := s.aircraftLandingGear
		s.aircraftLandingGear = s.varsToLandingGear(data)
		if previous != s.aircraftLandingGear {
			slog.Debug("updated landing gear", "landinggear", s.aircraftLandingGear)
			s.notification.Notify(fs.NotificationLandingGear)
		}

	case s.radioVarsID:
		previous := s.aircraftRadio
		s.aircraftRadio = s.varsToRadio(data)
		s.aircraftRadio.ComName = s.radioComSelected.Name
		s.aircraftRadio.NavName = s.radioNavSelected.Name
		if previous != s.aircraftRadio {
			slog.Debug("updated radio", "radio", s.aircraftRadio)
			s.notification.Notify(fs.NotificationRadio)
		}

	case s.weatherVarsID:
		previous := s.weather
		s.weather = s.varsToWeather(data)
		hw, xw := fs.CalculateCrosswindComponent(float64(s.weather.WindSpeed), float64(s.weather.WindDirection), s.coreInstruments.HeadingIndicator)
		s.weather.WindNorthSouthSpeed, s.weather.WindEastWestSpeed = int32(hw), int32(xw)
		if previous != s.weather {
			slog.Debug("updated weather", "weather", s.weather)
			s.notification.Notify(fs.NotificationWeather)
		}

	case s.navigationVarsID:
		previous := s.navigationRaw
		s.navigationRaw = s.varsToNavigationRaw(data)
		s.gpsDrivesNav1.Store(s.navigationRaw.gpsDrivesNav1)
		s.navigation = s.buildNavigation(s.navigationRaw)
		if previous != s.navigationRaw {
			s.notification.Notify(fs.NotificationNavigation)
		}

	case s.flightPlanVarsID:
		raw := s.varsToFlightPlanRaw(data)
		fp := s.rebuildFlightPlan(raw)
		if flightPlanChanged(s.gpsFlightPlan, fp) {
			s.gpsFlightPlan = fp
			s.notification.Notify(fs.NotificationFlightPlan)
		}

	default:
		slog.Error("received unknown simvar", "msg", obj, "data", data)
	}

	return nil
}
