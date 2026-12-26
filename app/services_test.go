package app

import (
	"testing"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/cockpit"
)

const efbType = "adapter.efbout"

// efbSetting is the EFB output's switch on an app's Services page.
func efbSetting(a *App) cockpit.Setting {
	secs, _ := (systemActions{a}).Settings(sysui.Page{Kind: sysui.PageServices})
	for _, s := range secs {
		if it, ok := settingIn([]cockpit.Section{s.Section}, setService+efbType); ok {
			return it
		}
	}
	return cockpit.Setting{}
}

// Any host switches a service for the cockpit, with no simulator too. It
// runs on the gateway only.
func TestServicesAreTheCockpits(t *testing.T) {
	simPC, tablet := twoHosts(t)
	act := systemActions{tablet}
	waitFor(t, "the switch on the tablet", func() bool { return efbSetting(tablet).ID != "" })
	if it := efbSetting(tablet); it.On || it.Title != "EFB output" || it.Note == "" {
		t.Fatalf("at the start: %+v", it)
	}
	if _, err := act.Set(sysui.Page{Kind: sysui.PageServices}, setService+efbType, "1"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the service on, on both hosts", func() bool { return efbSetting(simPC).On && efbSetting(tablet).On })
	if it := efbSetting(simPC); it.Value != "starts with the simulator" || it.Bad {
		t.Fatalf("with no simulator: %+v", it)
	}
	if simPC.keyOfType(efbType) != "" || tablet.keyOfType(efbType) != "" {
		t.Fatal("the service runs with no gateway")
	}

	if err := (systemActions{simPC}).Demo(true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the service on the gateway", func() bool {
		return simPC.keyOfType(efbType) != "" && efbSetting(tablet).Value == "running on sim-pc"
	})
	if tablet.keyOfType(efbType) != "" {
		t.Fatal("the service runs on a host that is not the gateway")
	}

	if _, err := act.Set(sysui.Page{Kind: sysui.PageServices}, setService+efbType, "0"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the service off", func() bool { return simPC.keyOfType(efbType) == "" && !efbSetting(simPC).On })
	if _, err := act.Set(sysui.Page{Kind: sysui.PageServices}, setService+"garmin.gtn625", "1"); err == nil {
		t.Fatal("a panel turned on as a service")
	}
}

// A service turned on before the profile had services stays on, and is in
// the profile once this host is the gateway. A later choice in the profile
// goes to the store, so the old one does not come back.
func TestServiceFromOldSettings(t *testing.T) {
	store := bus.NewMemStore()
	store.Set(enabledKey(efbType), "1")
	a := newTestApp(t, store, true)
	cp := cockpit.New(store)
	a.Instance.AddPanel(CockpitKey, cp)
	waitFor(t, "the service in the profile", func() bool { on, set := cp.Profile().Service(efbType); return on && set })
	waitFor(t, "the service to run", func() bool { return a.keyOfType(efbType) != "" })
	if err := a.SetEnabled(efbType, false); err != nil {
		t.Fatal(err)
	}
	if v, _ := store.Get(enabledKey(efbType)); v != "0" || a.keyOfType(efbType) != "" {
		t.Fatalf("turned off: store %q, running %q", v, a.keyOfType(efbType))
	}
	a.syncServices()
	if on, _ := cp.Profile().Service(efbType); on {
		t.Fatal("the old setting came back")
	}
}
