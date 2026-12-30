package cockpit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// Each host's settings, from any host. An instance's cockpit panel
// publishes them as the object "settings" and serves HOST_SETTING. The
// object says how each setting is shown as well as what it is, so a host
// shows the settings of another one that has settings it does not know.

// Object name, schema and capability of a host's settings.
const (
	SettingsObjName = "settings"
	SettingsSchema  = 1
	CapSettings     = "host.settings"
)

// settingsCheck is how often the settings are compared with what was sent.
// They hold counts and states that change by themselves, so it is slower
// than hostCheck; a change made by a person is sent at once.
var settingsCheck = 2 * time.Second

// Kinds of Setting. A reader shows a kind it does not know as text.
const (
	KindText   = ""       // Value, nothing to change
	KindSwitch = "switch" // On; set with "1" or "0"
	KindChoice = "choice" // Value is one of Options; set with another's Value
	KindAction = "action" // a button, Button; set with ""
	KindPick   = "pick"   // a KindChoice whose options show only while it is open
	KindEntry  = "entry"  // Value is typed: letters and digits. Set with them, "" to clear; On says there is one to clear
	KindFold   = "fold"   // the rest of the section's items, and Note, show only while it is open
)

// Pages a Section can be on, other than its host's own.
const (
	PageSimulator = "simulator"
	PageStatus    = "status"
)

// HostSettings is the object "settings". Fields are only added.
type HostSettings struct {
	Sections []Section `json:"sections"`
	// Data lists the sources of data this host has, for the Data page.
	Data []DataReport `json:"data,omitempty"`
	// NavFetch is this host's download of the OurAirports files, nil when it
	// can't download them.
	NavFetch *NavFetch `json:"navFetch,omitempty"`
}

// NavFetch is how a host's download of the OurAirports files is doing.
type NavFetch struct {
	Have bool   `json:"have,omitempty"` // it has the files in its own folder
	Busy bool   `json:"busy,omitempty"` // downloading now
	N    int64  `json:"n,omitempty"`    // bytes so far
	Err  string `json:"err,omitempty"`  // why the last one failed
}

// DataReport is a source of data as one host has it.
type DataReport struct {
	ID    string `json:"id"`              // panels.DataSource
	N     int    `json:"n,omitempty"`     // how many it gives: airports, tiles...
	Where string `json:"where,omitempty"` // the file or folder
	State string `json:"state,omitempty"` // what it is doing, if there is something to say
	Err   string `json:"err,omitempty"`   // why it can't be used
}

// Section is a group of settings under one heading.
type Section struct {
	Title string    `json:"title"`
	Note  string    `json:"note,omitempty"`
	Items []Setting `json:"items,omitempty"`
	// Page is the page the section is on. "", or one the reader does not
	// know, is the host's own page. An older reader shows all of them there.
	Page string `json:"page,omitempty"`
	// Group is the part of its page the section is in, a heading above it.
	Group string `json:"group,omitempty"`
	// Lists are options that several items share, by name (Setting.List).
	Lists map[string][]Option `json:"lists,omitempty"`
	// Checks is a table of tick boxes, for several on/off settings of each
	// of a list of things.
	Checks *Checks `json:"checks,omitempty"`
}

// Checks is a table of tick boxes: a row for each thing, a column for each
// setting.
type Checks struct {
	Cols []string   `json:"cols"`
	Rows []CheckRow `json:"rows"`
}

// CheckRow is a row of Checks, with a box for each column.
type CheckRow struct {
	Title string  `json:"title"`
	Boxes []Check `json:"boxes"`
}

// Check is one tick box, set like a KindSwitch. Without an ID the row does
// not have that column's setting, and its place is empty.
type Check struct {
	ID string `json:"id,omitempty"`
	On bool   `json:"on,omitempty"`
}

// Setting is one line of the settings.
type Setting struct {
	ID    string `json:"id,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Title string `json:"title"`
	Note  string `json:"note,omitempty"`  // a second, quieter line
	Value string `json:"value,omitempty"` // the text, or the option chosen
	On    bool   `json:"on,omitempty"`
	Bad   bool   `json:"bad,omitempty"` // Value says something is wrong

	Options []Option `json:"options,omitempty"`
	List    string   `json:"list,omitempty"` // the Section.Lists that holds the options, in place of Options
	Button  string   `json:"button,omitempty"`
	// Confirm is asked before the action is done; "" asks nothing.
	Confirm string `json:"confirm,omitempty"`
}

// Option is one of a choice's values.
type Option struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

// SettingEdit is the record of HOST_SETTING.
type SettingEdit struct {
	ID    string `json:"id"`
	Value string `json:"value,omitempty"`
}

func describeSettings(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdHostSetting)
	d.Owns = append(d.Owns, bus.ObjectSchema{Name: SettingsObjName, Min: SettingsSchema, Max: SettingsSchema})
	d.Caps = append(d.Caps, CapSettings)
}

// runSettings serves HOST_SETTING and keeps the object up to date until
// ctx ends.
func (p *Panel) runSettings(ctx context.Context, port bus.Port) {
	port.Objects().Watch(SettingsObjName, SettingsSchema, func(bus.Object) {}) // keep the other hosts' copies
	changed := make(chan struct{}, 1)
	port.Serve(labels.CmdHostSetting, func(c bus.Cmd) bus.Result {
		var e SettingEdit
		err := json.Unmarshal(c.Rec, &e)
		said := ""
		if err == nil {
			said, err = p.host.SetSetting(e.ID, e.Value)
		}
		select {
		case changed <- struct{}{}:
		default:
		}
		if err != nil {
			return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
		}
		return bus.Result{Status: labels.StatusOK, Rec: []byte(said)}
	})
	var last []byte
	var sent time.Time
	tk := time.NewTicker(settingsCheck)
	defer tk.Stop()
	for {
		b, err := json.Marshal(p.host.HostSettings())
		if err == nil && (!bytes.Equal(b, last) || time.Since(sent) >= hostResend) {
			port.Objects().Put(SettingsObjName, SettingsSchema, b)
			last, sent = b, time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		case <-changed:
		}
	}
}

// SettingsOf returns the settings of the instance of a cockpit panel, as
// last heard, and false for one that does not publish them.
func SettingsOf(port bus.Port, owner bus.PanelInfo) (HostSettings, bool) {
	var s HostSettings
	if owner.Desc == nil || !owner.Desc.HasCap(CapSettings) {
		return s, false
	}
	o, ok := port.Objects().Get(owner.Addr, SettingsObjName)
	if !ok || json.Unmarshal(o.Data, &s) != nil {
		return HostSettings{}, false
	}
	return s, true
}

// SendSetting changes a setting of the instance whose cockpit panel is at
// addr. It returns what that host says about it, if anything, or the error
// it answers with.
func SendSetting(ctx context.Context, port bus.Port, addr bus.Addr, e SettingEdit) (string, error) {
	b, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	r, err := port.Command(ctx, bus.To(addr), labels.CmdHostSetting, b)
	if err != nil {
		return "", err
	}
	if r.Status != labels.StatusOK {
		if len(r.Rec) > 0 {
			return "", errors.New(string(r.Rec))
		}
		return "", errors.New("cockpit: HOST_SETTING failed")
	}
	return string(r.Rec), nil
}
