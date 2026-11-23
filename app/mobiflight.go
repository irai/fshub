package app

import (
	"context"
	"path/filepath"
	"time"

	"github.com/irai/fshub/panel"
	"github.com/irai/fshub/panels/adapters/mobiflight"
)

// startMobiFlight opens the MobiFlight boards named on the command line
// and keeps them on the bus, reopening a board that is unplugged.
func (a *App) startMobiFlight(ctx context.Context) {
	if len(a.Opts.MobiFlight) == 0 {
		return
	}
	path := filepath.Join(ConfigDir(), "mobiflight.json")
	m, err := mobiflight.LoadMapping(path)
	if err != nil {
		a.Opts.Logger.Warn("fshub: MobiFlight mapping", "path", path, "error", err)
	}
	for _, port := range a.Opts.MobiFlight {
		panel.ExcludePort(port) // not a CSV panel
		go func(port string) {
			key := "mf:" + port
			for ctx.Err() == nil {
				rw, err := panel.OpenRaw(port, 115200)
				if err != nil {
					select {
					case <-ctx.Done():
						return
					case <-time.After(5 * time.Second):
					}
					continue
				}
				b := mobiflight.NewBoard(port, rw, m)
				a.Instance.AddPanel(key, b)
				<-b.Closed()
				a.Instance.RemovePanel(key)
			}
		}(port)
	}
}
