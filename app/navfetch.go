package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navdata"
)

// The Download button of the OurAirports files, on the Data page. The files
// go into fshub's own folder (navCache). The gateway holds the master copy
// and every other host takes its files (shareNavData), so the gateway is the
// host that downloads, whichever host the button is pressed on. With no
// gateway, the host it is pressed on does.

// setNavFetch is the button's setting id, on the Data page and as a
// HOST_SETTING to the host that downloads.
const setNavFetch = "navdata:download"

// navFetchTime is how long the download may take in all.
const navFetchTime = 10 * time.Minute

// navFetch is this host's download.
type navFetch struct {
	mu   sync.Mutex
	busy bool
	n    int64 // bytes so far
	err  string
	done chan struct{} // new files: shareNavData loads them
}

// ready returns the channel that says new files are in the folder.
func (f *navFetch) ready() chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done == nil {
		f.done = make(chan struct{}, 1)
	}
	return f.done
}

// startNavFetch downloads the files to this host, in the background.
func (a *App) startNavFetch() error {
	if a.Opts.Env.DataDir != "" {
		return errors.New("fshub: this host uses the files of its -data folder")
	}
	f := &a.navGet
	done := f.ready()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.busy {
		return nil // pressed twice
	}
	f.busy, f.n, f.err = true, 0, ""
	url := a.Opts.NavDataURL
	if url == "" {
		url = navdata.DownloadURL
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), navFetchTime)
		defer cancel()
		err := navdata.Download(ctx, &http.Client{}, url, a.navCache(), func(n int64) {
			f.mu.Lock()
			f.n = n
			f.mu.Unlock()
		})
		f.mu.Lock()
		defer f.mu.Unlock()
		f.busy = false
		if err != nil {
			f.err = err.Error()
			a.Opts.Logger.Error("fshub: downloading the OurAirports files", "error", err)
			return
		}
		a.Opts.Logger.Info("fshub: OurAirports files downloaded", "dir", a.navCache(), "bytes", f.n)
		select {
		case done <- struct{}{}:
		default:
		}
	}()
	return nil
}

// navFetchState is what the other hosts are told of this host's download,
// nil when it has a -data folder and so nothing to download.
func (a *App) navFetchState() *cockpit.NavFetch {
	if a.Opts.Env.DataDir != "" {
		return nil
	}
	s := &cockpit.NavFetch{Have: navdata.Have(a.navCache())}
	f := &a.navGet
	f.mu.Lock()
	defer f.mu.Unlock()
	s.Busy, s.N, s.Err = f.busy, f.n, f.err
	return s
}

// navFetcher is the host that downloads for the cockpit and how it is doing:
// the gateway, or this host with no gateway. state is nil when nobody should:
// the gateway has a -data folder, or an fshub too old to download.
func (a *App) navFetcher(port bus.Port) (instance uint64, state *cockpit.NavFetch) {
	me := a.Instance.ID()
	gateway := me
	for _, p := range port.Directory().ByRole("sim") {
		gateway = p.Instance
	}
	if gateway == me {
		return me, a.navFetchState()
	}
	for _, c := range port.Directory().ByRole(cockpit.Role) {
		if c.Instance == gateway {
			hs, _ := cockpit.SettingsOf(port, c)
			return gateway, hs.NavFetch
		}
	}
	return gateway, nil
}

// pressNavFetch is the button, on any host.
func (a *App) pressNavFetch() (string, error) {
	port, err := a.cockpitPort()
	if err != nil {
		return "", err
	}
	host, state := a.navFetcher(port)
	if state == nil {
		return "", errors.New("the gateway can't download: it uses a -data folder, or needs a newer fshub")
	}
	return (systemActions{a}).Set(sysui.Page{Kind: sysui.PageHost, Host: host}, setNavFetch, "1")
}

// navFetchRow puts the button, and how the download is doing, on an
// OurAirports source that is on. given says that a host was given its files
// with -data: the gateway takes those, so an update would not last.
func navFetchRow(src *sysui.BandSource, st *cockpit.NavFetch, given bool) {
	switch {
	case st == nil:
		return
	case st.Busy:
		src.State, src.Bad = fmt.Sprintf("Downloading, %d MB", st.N/1e6), false
		return
	case st.Err != "":
		src.Where, src.State, src.Bad = strings.ToUpper(st.Err[:1])+st.Err[1:], "Download failed", true
		src.Button = "Try again"
	case st.Have && !given:
		src.Button = "Update"
	case !st.Have && !given:
		src.Where, src.Button = "Airports and navaids of the whole world. Free, about 20 MB.", "Download"
	}
	if src.Button != "" {
		src.ButtonID = setNavFetch
	}
}
