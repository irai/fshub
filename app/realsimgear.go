package app

import (
	"context"
	"strings"
	"time"

	"go.bug.st/serial/enumerator"

	"github.com/irai/fshub/panel"
	"github.com/irai/fshub/panels/adapters/realsimgear"
)

// startRealSimGear finds RealSimGear bezels on USB by vendor id and puts
// each on the bus while it is plugged in. No setting is needed. A port that
// can't be opened (RealSimGear's own connector has it) is tried again
// quietly, so the two programs never fight over it.
func (a *App) startRealSimGear(ctx context.Context) {
	log := a.Opts.Logger
	active := map[string]bool{}
	done := make(chan string)
	tk := time.NewTicker(5 * time.Second)
	defer tk.Stop()
	for {
		ports, err := enumerator.GetDetailedPortsList()
		if err == nil {
			for _, p := range ports {
				if !p.IsUSB || !strings.EqualFold(p.VID, realsimgear.VID) || active[p.Name] {
					continue
				}
				active[p.Name] = true
				go func(name string) {
					a.hostRealSimGear(ctx, name)
					select {
					case done <- name:
					case <-ctx.Done():
					}
				}(p.Name)
			}
		}
		select {
		case <-ctx.Done():
			return
		case name := <-done:
			delete(active, name)
			log.Debug("realsimgear: port free", "port", name)
		case <-tk.C:
		}
	}
}

// hostRealSimGear opens one port, waits for the identification line and
// keeps the bezel on the bus until it is unplugged.
func (a *App) hostRealSimGear(ctx context.Context, name string) {
	log := a.Opts.Logger
	rw, err := panel.OpenRaw(name, 115200)
	if err != nil {
		log.Debug("realsimgear: cannot open port", "port", name, "error", err)
		return
	}
	b, err := realsimgear.Open(name, rw, 4*time.Second) // the unit identifies itself every 3 s
	if err != nil {
		log.Warn("realsimgear: unit not recognised", "port", name, "error", err)
		return
	}
	id := b.Ident()
	key := "rsg:" + id.Serial
	log.Info("realsimgear: bezel connected", "model", id.Model, "unit", id.Unit, "firmware", id.Firmware, "port", name)
	a.Instance.AddPanel(key, b)
	select {
	case <-b.Closed():
	case <-ctx.Done():
	}
	a.Instance.RemovePanel(key)
	log.Info("realsimgear: bezel disconnected", "model", id.Model, "port", name)
}
