package xplane

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/irai/fshub/fs"
)

// X-Plane's web API (X-Plane 12.1.1 and later; flights need 12.4): HTTP and
// JSON on the local machine only, port 8086 unless X-Plane was started with
// --web_server_port. "X-Plane Web API" and "Flight Initialization API" on
// developer.x-plane.com.
//
// The link uses it to move the aircraft: it starts a new flight in the air
// (POST /api/v3/flight with lle_air_start), as X-Plane's own Flight
// Configuration screen does. A VEHX message moved the aircraft but left
// X-Plane's simulation stopped, not paused and never recovering, twice
// (2026-11-28, 2026-12-05).

// webAPI is the address of X-Plane's web API; tests change it.
var webAPI = "http://127.0.0.1:8086"

// ErrNoWebAPI means X-Plane's web API did not answer: X-Plane before 12.4,
// started with --no_web_server, or with incoming traffic turned off in its
// network settings.
var ErrNoWebAPI = errors.New("xplane: the web API did not answer (X-Plane 12.4 or later is needed, with incoming traffic allowed in Settings > Network)")

// webTimeout is how long a request to the web API may take. Starting a
// flight has webFlightTimeout: X-Plane answers it once it has loaded the
// flight, about 20 s later, and a move was reported as failed although
// it was made. Tests shorten them.
var (
	webTimeout       = 5 * time.Second
	webFlightTimeout = 45 * time.Second
)

var webClient = &http.Client{}

// webDo sends a request to the web API and decodes the JSON answer into out
// (if not nil).
func webDo(ctx context.Context, method, p string, body, out any) error {
	return webDoWait(ctx, webTimeout, method, p, body, out)
}

// webDoWait is webDo with the time the request may take.
func webDoWait(ctx context.Context, wait time.Duration, method, p string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, webAPI+p, r)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := webClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoWebAPI, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %s %s: %s", ErrNoWebAPI, method, p, resp.Status)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("xplane: web API %s %s: %s %s", method, p, resp.Status, strings.TrimSpace(string(b)))
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return fmt.Errorf("xplane: web API %s %s: %w", method, p, err)
		}
	}
	return nil
}

// webDataref reads a dataref's value through the web API into out: a
// float64 for numbers, a string for byte data.
func webDataref(ctx context.Context, name string, out any) error {
	var list struct {
		Data []struct {
			ID        int64  `json:"id"`
			ValueType string `json:"value_type"`
		} `json:"data"`
	}
	if err := webDo(ctx, http.MethodGet, "/api/v3/datarefs?filter[name]="+url.QueryEscape(name), nil, &list); err != nil {
		return err
	}
	if len(list.Data) == 0 {
		return fmt.Errorf("xplane: no dataref %s", name)
	}
	var v struct {
		Data json.RawMessage `json:"data"`
	}
	if err := webDo(ctx, http.MethodGet, fmt.Sprintf("/api/v3/datarefs/%d/value", list.Data[0].ID), nil, &v); err != nil {
		return err
	}
	if s, ok := out.(*string); ok && list.Data[0].ValueType == "data" {
		var b64 string
		if err := json.Unmarshal(v.Data, &b64); err != nil {
			return err
		}
		b, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return err
		}
		*s = string(bytes.TrimRight(b, "\x00"))
		return nil
	}
	return json.Unmarshal(v.Data, out)
}

// Idle is why X-Plane does not answer on UDP although it runs.
type Idle int

// Idle states.
const (
	NotFound Idle = iota // the web API does not answer either: not running, as far as fshub can tell
	NoFlight             // running with no flight: at its main menu, or loading
	NoAnswer             // a flight is loaded, but UDP port 49000 does not answer
)

// idleTimeout is how long WhyIdle may take. The election waits for it.
const idleTimeout = time.Second

// WhyIdle asks X-Plane's web API why XplaneIsRunning found nothing. At its
// main menu X-Plane 12.4 answers no RREF request, and its web API answers
// but has no datarefs until a flight is loaded (2026-12-26).
func WhyIdle(ctx context.Context) Idle {
	ctx, cancel := context.WithTimeout(ctx, idleTimeout)
	defer cancel()
	var c struct {
		XPlane struct {
			Version string `json:"version"`
		} `json:"x-plane"`
	}
	if err := webDo(ctx, http.MethodGet, "/api/capabilities", nil, &c); err != nil || c.XPlane.Version == "" {
		return NotFound
	}
	var paused float64
	if err := webDataref(ctx, "sim/time/paused", &paused); err != nil {
		return NoFlight
	}
	return NoAnswer
}

// airStart is the Flight Initialization API's request for a flight that
// starts in the air.
type airStart struct {
	Aircraft     airStartAircraft `json:"aircraft"`
	LLEAirStart  airStartLLE      `json:"lle_air_start"`
	EngineStatus struct {
		AllEngines struct {
			Running bool `json:"running"`
		} `json:"all_engines"`
	} `json:"engine_status"`
	LocalTime *airStartTime `json:"local_time,omitempty"`
}

// newAirStart is the request that moves the loaded aircraft (acf, livery)
// to p, with the engines running. speedMS is the speed to fly at; 0 asks
// X-Plane for its cruise speed. at, if not nil, keeps the date and time.
func newAirStart(p fs.Position, acf, livery string, speedMS float64, at *airStartTime) airStart {
	s := airStart{
		Aircraft: airStartAircraft{Path: acf, Livery: livery},
		LLEAirStart: airStartLLE{
			Latitude:    p.Lat,
			Longitude:   p.Lon,
			ElevationM:  p.AltFt * 0.3048,
			HeadingTrue: p.HeadingTrue,
			SpeedMS:     speedMS,
		},
		LocalTime: at,
	}
	if speedMS <= 0 {
		s.LLEAirStart.SpeedMS, s.LLEAirStart.SpeedEnum = 0, "cruise"
	}
	s.EngineStatus.AllEngines.Running = true
	return s
}

// startInAir moves the aircraft through the web API: it reads the loaded
// aircraft, its livery and the sim's date and time, and starts a new flight
// with them at p. X-Plane reloads the aircraft, so its systems start as a
// new flight does (failures fixed, default fuel).
func startInAir(ctx context.Context, p fs.Position, speedMS float64) error {
	var acf, livery string
	if err := webDataref(ctx, "sim/aircraft/view/acf_relative_path", &acf); err != nil {
		return err
	}
	if acf == "" {
		return errors.New("xplane: no aircraft loaded")
	}
	if err := webDataref(ctx, "sim/aircraft/view/acf_livery_path", &livery); err != nil {
		return err
	}
	var at *airStartTime
	var day, sec float64
	if webDataref(ctx, "sim/time/local_date_days", &day) == nil && webDataref(ctx, "sim/time/local_time_sec", &sec) == nil {
		at = &airStartTime{DayOfYear: int(day), Hours: sec / 3600}
	}
	var res struct {
		ErrorCode string `json:"error_code"`
	}
	body := newAirStart(p, strings.ReplaceAll(acf, `\`, "/"), liveryName(livery), speedMS, at)
	if err := webDoWait(ctx, webFlightTimeout, http.MethodPost, "/api/v3/flight", body, &res); err != nil {
		return err
	}
	if res.ErrorCode != "" && res.ErrorCode != "success" {
		return fmt.Errorf("xplane: new flight: %s", res.ErrorCode)
	}
	return nil
}

type airStartAircraft struct {
	Path   string `json:"path"`
	Livery string `json:"livery,omitempty"`
}

type airStartLLE struct {
	Latitude       float64 `json:"latitude"`
	Longitude      float64 `json:"longitude"`
	ElevationM     float64 `json:"elevation_in_meters"`
	HeadingTrue    float64 `json:"heading_true"`
	SpeedMS        float64 `json:"speed_in_meters_per_second,omitempty"`
	SpeedEnum      string  `json:"speed_enum,omitempty"`
	PitchInDegrees float64 `json:"pitch_in_degrees"`
}

type airStartTime struct {
	DayOfYear int     `json:"day_of_year"`
	Hours     float64 `json:"time_in_24_hours"`
}

// liveryName is the livery folder's name from sim/aircraft/view/
// acf_livery_path ("Aircraft/.../liveries/Name/"); "" for the default.
func liveryName(p string) string {
	p = strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/")
	if p == "" || !strings.Contains(p, "liveries/") {
		return ""
	}
	return path.Base(p)
}
