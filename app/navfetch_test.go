package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navdata"
)

// The Download button on the tablet makes the gateway download. Both hosts
// then have the files, without a restart of a panel. When the web site can't
// be reached, the page says so.
func TestDownloadButton(t *testing.T) {
	was := navDataCheck
	navDataCheck = 200 * time.Millisecond
	t.Cleanup(func() { navDataCheck = was })
	var asked atomic.Int32
	var down atomic.Bool
	down.Store(true)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "airports.csv":
			w.Write([]byte("ident,type,name,latitude_deg,longitude_deg\nXMPA,small_airport,Example,-33.9,151.0\n"))
		case "navaids.csv":
			w.Write([]byte("ident,name,type,frequency_khz,latitude_deg,longitude_deg\nXMP,Example,VOR-DME,115400,-33.9,151.0\n"))
		case "runways.csv":
			w.Write([]byte("airport_ident,length_ft\n"))
		default:
			w.Write([]byte("airport_ident,type,frequency_mhz\n"))
		}
	}))
	t.Cleanup(web.Close)

	simPC, tablet := twoHosts(t)
	simPC.Opts.NavDataURL = web.URL + "/" // the tablet's leads nowhere
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 2)
	for _, a := range []*App{simPC, tablet} {
		go func() { a.shareNavData(ctx); done <- struct{}{} }()
	}
	t.Cleanup(func() { cancel(); <-done; <-done })
	if err := (systemActions{simPC}).Demo(true); err != nil {
		t.Fatal(err)
	}
	env := simPC.env()
	if len(env.DB.Find("YSSY", geo.LatLon{})) == 0 {
		t.Fatal("not the built-in sample at the start")
	}
	act, page := systemActions{tablet}, sysui.Page{Kind: sysui.PageData}
	row := func(a *App) sysui.BandSource {
		_, src := bandOf(a, panels.DataAirports, panels.SourceOurAirports)
		return src
	}
	waitFor(t, "the button", func() bool {
		p, err := tablet.cockpitPort()
		if err != nil { // the cockpit panel is not on the bus yet
			return false
		}
		h, _ := tablet.navFetcher(p)
		return h == simPC.Instance.ID() && row(tablet).Button == "Download"
	})
	press := func() {
		t.Helper()
		if _, err := act.Set(page, row(tablet).ButtonID, "1"); err != nil {
			t.Fatal(err)
		}
	}
	press()
	waitFor(t, "the failure on the tablet", func() bool {
		b, _ := bandOf(tablet, panels.DataAirports, "")
		src := row(tablet)
		return b.Bad && src.Bad && src.Button == "Try again" && strings.Contains(src.Where, "503")
	})
	down.Store(false)
	press()
	waitFor(t, "the new airports on the gateway", func() bool {
		l := env.DB.Find("XMPA", geo.LatLon{})
		return len(l) == 1 && l[0].Source == navdb.SourceOpenData
	})
	if len(env.DB.Find("YSSY", geo.LatLon{})) != 0 {
		t.Fatal("the sample is still there")
	}
	waitFor(t, "a copy on the tablet", func() bool { return navdata.Have(tablet.navCache()) })
	waitFor(t, "in use, with an update offered", func() bool {
		src := row(tablet)
		return src.State == "In use" && !src.Bad && src.Button == "Update"
	})
	if n := asked.Load(); n != 1+4 {
		t.Errorf("the web site was asked %d times", n)
	}
}

// When there is a button.
func TestNavFetchRow(t *testing.T) {
	for _, c := range []struct {
		name          string
		st            *cockpit.NavFetch
		given         bool
		button, state string
	}{
		{"nobody can", nil, false, "", "In use"},
		{"no files", &cockpit.NavFetch{}, false, "Download", "In use"},
		{"files", &cockpit.NavFetch{Have: true}, false, "Update", "In use"},
		{"another host has a -data folder", &cockpit.NavFetch{Have: true}, true, "", "In use"},
		{"busy", &cockpit.NavFetch{Busy: true, N: 8_400_000}, false, "", "Downloading, 8 MB"},
		{"failed", &cockpit.NavFetch{Err: "no network"}, false, "Try again", "Download failed"},
	} {
		src := sysui.BandSource{State: "In use"}
		navFetchRow(&src, c.st, c.given)
		if src.Button != c.button || src.State != c.state || (src.ButtonID != "") != (c.button != "") {
			t.Errorf("%s: %+v", c.name, src)
		}
	}
}

// A host started with -data keeps its files.
func TestNoDownloadOverDataFolder(t *testing.T) {
	a := &App{}
	a.Opts.Env.DataDir = t.TempDir()
	if a.startNavFetch() == nil || a.navFetchState() != nil {
		t.Fatal("it would download")
	}
}
