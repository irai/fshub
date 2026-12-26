package xplane

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
)

// fakeWebAPI serves the datarefs startInAir reads and records the flight
// it is asked to start, answering it after flightDelay (none if not given).
func fakeWebAPI(t *testing.T, status int, flightDelay ...time.Duration) (got *map[string]any) {
	t.Helper()
	refs := map[string]struct {
		id  int
		typ string
		val any
	}{
		"sim/aircraft/view/acf_relative_path": {1, "data", base64.StdEncoding.EncodeToString([]byte("Aircraft/Laminar Research/Beechcraft Baron 58/Baron_58.acf\x00\x00"))},
		"sim/aircraft/view/acf_livery_path":   {2, "data", base64.StdEncoding.EncodeToString([]byte("Aircraft/Laminar Research/Beechcraft Baron 58/liveries/Blue/\x00"))},
		"sim/time/local_date_days":            {3, "int", 345},
		"sim/time/local_time_sec":             {4, "float", 47700.0},
	}
	got = new(map[string]any)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/datarefs":
			d, ok := refs[r.URL.Query().Get("filter[name]")]
			list := []any{}
			if ok {
				list = append(list, map[string]any{"id": d.id, "value_type": d.typ})
			}
			json.NewEncoder(w).Encode(map[string]any{"data": list})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v3/datarefs/"):
			for _, d := range refs {
				if r.URL.Path == fmt.Sprintf("/api/v3/datarefs/%d/value", d.id) {
					json.NewEncoder(w).Encode(map[string]any{"data": d.val})
					return
				}
			}
			http.NotFound(w, r)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/flight":
			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("content type %q", r.Header.Get("Content-Type"))
			}
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, got); err != nil {
				t.Errorf("body %s: %v", b, err)
			}
			for _, d := range flightDelay {
				time.Sleep(d) // X-Plane loading the flight
			}
			w.WriteHeader(status)
			fmt.Fprint(w, `{"error_code":"success"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := webAPI
	webAPI = srv.URL
	t.Cleanup(func() { webAPI = old })
	return got
}

// WhyIdle tells X-Plane at its menu (the web API answers, with no
// datarefs) from one that is not running and one with a flight. The menu's
// answers are as X-Plane 12.4.4 gave them (2026-12-26).
func TestWhyIdle(t *testing.T) {
	flight, status := false, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/capabilities":
			w.WriteHeader(status)
			fmt.Fprint(w, `{"api":{"versions":["v1","v2","v3"]},"x-plane":{"version":"12.4.4"}}`)
		case flight && r.URL.Path == "/api/v3/datarefs":
			fmt.Fprint(w, `{"data":[{"id":7,"value_type":"int"}]}`)
		case flight && r.URL.Path == "/api/v3/datarefs/7/value":
			fmt.Fprint(w, `{"data":0}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error_code":"invalid_dataref_name"}`)
		}
	}))
	old := webAPI
	webAPI = srv.URL
	t.Cleanup(func() { webAPI = old })
	check := func(name string, want Idle) {
		t.Helper()
		if got := WhyIdle(context.Background()); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	check("at the menu", NoFlight)
	flight = true
	check("in a flight", NoAnswer)
	status = http.StatusForbidden
	check("incoming traffic off", NotFound)
	srv.Close()
	check("not running", NotFound)
}

// The move starts a new flight in the air with the loaded aircraft and
// livery, the sim's date and time, the engines running, at the true
// airspeed for the IAS asked for. A VEHX move left X-Plane's simulation
// stopped (2026-11-28, 2026-12-05).
func TestStartInAir(t *testing.T) {
	got := fakeWebAPI(t, http.StatusOK)
	p := fs.Position{Lat: -33.9, Lon: 151.1, AltFt: 5000, HeadingTrue: 90}
	if err := startInAir(context.Background(), p, tasMS(120, p.AltFt)); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(*got)
	var s airStart
	json.Unmarshal(b, &s)
	if s.Aircraft.Path != "Aircraft/Laminar Research/Beechcraft Baron 58/Baron_58.acf" || s.Aircraft.Livery != "Blue" {
		t.Errorf("aircraft %+v", s.Aircraft)
	}
	l := s.LLEAirStart
	if l.Latitude != -33.9 || l.Longitude != 151.1 || math.Abs(l.ElevationM-1524) > 0.01 || l.HeadingTrue != 90 || l.SpeedEnum != "" {
		t.Errorf("start %+v", l)
	}
	if want := 120 * 1.1 / 1.943844; math.Abs(l.SpeedMS-want) > 0.01 {
		t.Errorf("speed %.2f m/s, want %.2f", l.SpeedMS, want)
	}
	if !s.EngineStatus.AllEngines.Running {
		t.Error("engines not running")
	}
	if s.LocalTime == nil || s.LocalTime.DayOfYear != 345 || s.LocalTime.Hours != 13.25 {
		t.Errorf("time %+v", s.LocalTime)
	}
	// exactly one start and one speed
	if _, ok := (*got)["lle_air_start"].(map[string]any)["speed_enum"]; ok {
		t.Error("speed_enum sent with a speed")
	}
}

// With no speed, X-Plane's cruise speed; with the web API off, ErrNoWebAPI.
func TestStartInAirNoSpeedNoAPI(t *testing.T) {
	got := fakeWebAPI(t, http.StatusOK)
	if err := startInAir(context.Background(), fs.Position{Lat: 1, Lon: 2, AltFt: 3000}, 0); err != nil {
		t.Fatal(err)
	}
	l := (*got)["lle_air_start"].(map[string]any)
	if l["speed_enum"] != "cruise" || l["speed_in_meters_per_second"] != nil {
		t.Errorf("start %v", l)
	}

	fakeWebAPI(t, http.StatusForbidden)
	if err := startInAir(context.Background(), fs.Position{}, 50); !errors.Is(err, ErrNoWebAPI) {
		t.Errorf("forbidden: %v", err)
	}
	webAPI = "http://127.0.0.1:1"
	if err := startInAir(context.Background(), fs.Position{}, 50); !errors.Is(err, ErrNoWebAPI) {
		t.Errorf("no server: %v", err)
	}
}

// X-Plane answers a new flight once it has loaded it, about 20 s later,
// longer than any other request may take. The move used to be reported as
// failed (the web API "did not answer") although X-Plane made it.
func TestStartInAirWaitsForTheFlight(t *testing.T) {
	oldWeb, oldFlight := webTimeout, webFlightTimeout
	t.Cleanup(func() { webTimeout, webFlightTimeout = oldWeb, oldFlight })
	webTimeout, webFlightTimeout = 100*time.Millisecond, 2*time.Second

	fakeWebAPI(t, http.StatusOK, 300*time.Millisecond)
	if err := startInAir(context.Background(), fs.Position{Lat: 1, Lon: 2, AltFt: 3000}, 50); err != nil {
		t.Fatalf("slow flight start: %v", err)
	}

	webFlightTimeout = 150 * time.Millisecond
	if err := startInAir(context.Background(), fs.Position{Lat: 1, Lon: 2, AltFt: 3000}, 50); !errors.Is(err, ErrNoWebAPI) {
		t.Errorf("flight start past its time: %v", err)
	}
}

func TestLiveryName(t *testing.T) {
	for in, want := range map[string]string{
		"": "",
		"Aircraft/Laminar Research/Beechcraft Baron 58/liveries/Blue/": "Blue",
		`Aircraft\X\liveries\Red`:                                      "Red",
		"Aircraft/X/":                                                  "",
	} {
		if got := liveryName(in); got != want {
			t.Errorf("liveryName(%q) = %q, want %q", in, got, want)
		}
	}
}
