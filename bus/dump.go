package bus

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Dump joins the bus as a listener (no panels) and writes the instance
// table, the panel directory and per-label rates and bytes to w every
// period, until ctx ends. It is `fshub bus dump`.
func Dump(ctx context.Context, cfg Config, w io.Writer, period time.Duration) error {
	type stat struct {
		frames, bytes int
	}
	var mu sync.Mutex
	stats := map[string]*stat{}
	total := stat{}
	cfg.Tap = func(p Packet) {
		mu.Lock()
		defer mu.Unlock()
		total.frames++
		total.bytes += len(p.Data) + 42 // UDP/IP/Ethernet headers
		b := p.Data
		for len(b) > 0 {
			f, rest, err := codec.ParseFrame(b)
			if err != nil {
				return
			}
			b = rest
			name := labels.Info(labels.Label(f.Label)).Name
			switch {
			case f.Flags&codec.FlagCommand != 0:
				name = "cmd " + labels.CmdName(labels.Cmd(f.Label))
			case f.Flags&codec.FlagAck != 0:
				name = "ack " + labels.CmdName(labels.Cmd(f.Label))
			}
			s := stats[name]
			if s == nil {
				s = &stat{}
				stats[name] = s
			}
			s.frames++
			s.bytes += codec.HeaderLen + len(f.Body)
		}
	}
	in, err := New(cfg)
	if err != nil {
		return err
	}
	go in.Run(ctx)
	tk := time.NewTicker(period)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
		}
		secs := period.Seconds()
		fmt.Fprintf(w, "\n== %s ==\n", time.Now().Format("15:04:05"))
		fmt.Fprintln(w, "instances:")
		for _, p := range in.Peers() {
			fmt.Fprintf(w, "  %-16s %-12s proto %d.%d  %-9s epoch %d sim %d  %s\n", strconv.FormatUint(p.ID, 16), p.Host, p.ProtoMajor, p.ProtoMinor, p.Role, p.Epoch, p.Sim, p.App)
		}
		fmt.Fprintln(w, "panels:")
		for _, p := range in.Directory().List() {
			typ, roles := "?", ""
			if p.Desc != nil {
				typ = p.Desc.Type
				roles = fmt.Sprint(p.Desc.Roles)
			}
			state := ""
			if !p.Confirmed {
				state = " (pending)"
			}
			fmt.Fprintf(w, "  %-8s addr %3d  %-18s on %-12s %s%s\n", p.Name(), p.Addr, typ, p.Host, roles, state)
		}
		mu.Lock()
		var names []string
		for n := range stats {
			names = append(names, n)
		}
		sort.Strings(names)
		if s, ok := in.Latest(labels.SimInfo, 0); ok {
			si := labels.DecodeSimInfo(s.Rec)
			fmt.Fprintf(w, "simulator %s: %.0f messages/s received, %.0f sent by the gateway\n", si.Sim, si.SimRxHz, si.SimTxHz)
		}
		fmt.Fprintf(w, "traffic: %.0f datagrams/s, %.1f KB/s\n", float64(total.frames)/secs, float64(total.bytes)/secs/1024)
		for _, n := range names {
			s := stats[n]
			fmt.Fprintf(w, "  %-22s %6.1f /s %8.0f B/s\n", n, float64(s.frames)/secs, float64(s.bytes)/secs)
		}
		stats = map[string]*stat{}
		total = stat{}
		mu.Unlock()
	}
}
