// Package native is the host side of native fsbus hardware panels (TinyGo
// Picos using firmware/fsbuspico). After the CSV-style identify answers
// with protocol "fsbus-*", the USB link carries COBS-framed fsbus frames
// and this proxy makes the Pico a normal panel on the bus: its labels are
// published, the labels it subscribes to are forwarded to it (and only
// those), and commands go both ways.
package native

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/firmware/fsbuspico"
	"github.com/irai/fshub/panels/avsys"
)

// IsNative reports whether an identify protocol string is native fsbus.
func IsNative(protocol string) bool { return strings.HasPrefix(protocol, "fsbus-") }

// Proxy is a native panel on the bus.
type Proxy struct {
	r     *bufio.Reader
	w     io.Writer
	close func() error
	desc  bus.Descriptor
	dec   *codec.SerialDecoder
	done  chan struct{}

	wmu     sync.Mutex
	mu      sync.Mutex
	pending map[uint32]chan uint8
	req     uint32
	early   [][]byte        // frames read while waiting for the descriptor
	ctl     *avsys.Controls // the panel's units of the systems it controls
}

// Open reads the panel's descriptor from the link (sent right after the
// identify answer) and returns the proxy.
func Open(r *bufio.Reader, w io.Writer, close func() error, wait time.Duration) (*Proxy, error) {
	p := &Proxy{r: r, w: w, close: close, dec: codec.NewSerialDecoder(codec.MaxDatagram + 64), done: make(chan struct{}), pending: map[uint32]chan uint8{}}
	type res struct {
		d   bus.Descriptor
		err error
	}
	ch := make(chan res, 1)
	go func() {
		for {
			f, err := p.next()
			if err != nil {
				ch <- res{err: err}
				return
			}
			fr, _, err := codec.ParseFrame(f)
			if err == nil && labels.Label(fr.Label) == labels.Heartbeat {
				if v, ok := fr.Record(fsbuspico.TagDescriptor); ok {
					d, err := bus.DecodeDescriptor(v)
					ch <- res{d, err}
					return
				}
			}
			p.early = append(p.early, append([]byte(nil), f...))
		}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		d := r.d
		d.Kind = bus.KindHardwareNative
		if t, ok := labels.TypeByName(d.Type); ok {
			d.TypeCode, d.Short = t.Code, t.Short
		} else {
			d.Short = "HW"
		}
		p.desc = d
		return p, nil
	case <-time.After(wait):
		close()
		return nil, errors.New("native: no descriptor from the panel")
	}
}

// next reads one serial packet.
func (p *Proxy) next() ([]byte, error) {
	for {
		c, err := p.r.ReadByte()
		if err != nil {
			return nil, err
		}
		f, ok, _ := p.dec.Feed(c)
		if ok {
			return f, nil
		}
	}
}

// Done is closed when the panel disconnects.
func (p *Proxy) Done() <-chan struct{} { return p.done }

// Descriptor implements bus.Panel.
func (p *Proxy) Descriptor() bus.Descriptor { return p.desc }

func (p *Proxy) send(frame []byte) error {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	_, err := p.w.Write(codec.AppendSerial(nil, frame))
	return err
}

// Run implements bus.Panel.
func (p *Proxy) Run(ctx context.Context, port bus.Port) error {
	defer func() {
		select {
		case <-p.done:
		default:
			close(p.done)
		}
	}()
	go func() {
		<-ctx.Done()
		p.close()
	}()
	// labels the panel wants: only these cross the USB link
	if len(p.desc.Subscribes) > 0 {
		ch := port.Subscribe(p.desc.Subscribes...)
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case s := <-ch:
					bl := codec.Begin(nil, codec.Header{Label: uint16(s.Label), Src: uint8(s.Src), Status: s.Status, Seq: s.Seq})
					bl.Add(labels.TagValue, s.Rec)
					p.send(bl.Finish())
				}
			}
		}()
	}
	// a panel whose descriptor lists a function's role is a unit of that
	// function's system (panels/avsys): its SIM_* commands for the
	// system's variables become changes to the system's shared state
	var fns []string
	for _, fn := range avsys.AllControls {
		if p.desc.HasRole(avsys.Role(fn)) {
			fns = append(fns, fn)
		}
	}
	ctl := avsys.NewControls("native", fns...)
	ctl.Start(ctx, port)
	p.mu.Lock()
	p.ctl = ctl
	p.mu.Unlock()
	// commands to the panel
	for _, id := range p.desc.Accepts {
		id := id
		port.Serve(id, func(c bus.Cmd) bus.Result { return p.toPanel(id, c.Rec) })
	}
	for _, f := range p.early {
		p.handle(ctx, port, f)
	}
	p.early = nil
	for {
		f, err := p.next()
		if err != nil {
			return nil // unplugged
		}
		p.handle(ctx, port, f)
	}
}

func (p *Proxy) handle(ctx context.Context, port bus.Port, b []byte) {
	for len(b) > 0 {
		f, rest, err := codec.ParseFrame(b)
		if err != nil {
			return
		}
		b = rest
		switch {
		case f.Flags&codec.FlagAck != 0:
			v, _ := f.Record(1)
			r := codec.NewReader(v)
			req, st := r.U32(), r.U8()
			p.mu.Lock()
			if ch := p.pending[req]; ch != nil {
				ch <- st
			}
			p.mu.Unlock()
		case f.Flags&codec.FlagCommand != 0:
			v, _ := f.Record(1)
			r := codec.NewReader(v)
			req := r.U32()
			to := bus.Addr(r.U8())
			rec, _ := f.Record(2)
			role, _ := f.Record(fsbuspico.TagRole)
			sel := bus.ToRole(string(role))
			if to != 0 {
				sel = bus.To(to)
			}
			id := labels.Cmd(f.Label)
			rec = append([]byte(nil), rec...)
			p.mu.Lock()
			ctl := p.ctl
			p.mu.Unlock()
			go func() {
				cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
				defer cancel()
				var res bus.Result
				if sel.Role == "sim" && ctl != nil && ctl.Take(id, rec) {
					res = bus.OK
				} else {
					res, _ = port.Command(cctx, sel, id, rec)
				}
				w := codec.Writer{}
				w.U32(req)
				w.U8(res.Status)
				w.U64(0)
				bl := codec.Begin(nil, codec.Header{Flags: codec.FlagAck, Label: uint16(id)})
				bl.Add(1, w.B)
				p.send(bl.Finish())
			}()
		case labels.Label(f.Label) == labels.Heartbeat:
			// a re-sent descriptor: ignore (the panel restarted)
		default:
			rec, _ := f.Record(labels.TagValue)
			var items [][]byte
			body := f.Body
			for len(body) > 0 {
				tag, v, r, err := codec.NextRecord(body)
				if err != nil {
					break
				}
				if tag == labels.TagItem {
					items = append(items, append([]byte(nil), v...))
				}
				body = r
			}
			port.Publish(labels.Label(f.Label), f.Status, append([]byte(nil), rec...), items...)
		}
	}
}

// toPanel sends a command to the panel and waits for its ack.
func (p *Proxy) toPanel(id labels.Cmd, rec []byte) bus.Result {
	p.mu.Lock()
	p.req++
	req := p.req
	ch := make(chan uint8, 1)
	p.pending[req] = ch
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.pending, req)
		p.mu.Unlock()
	}()
	w := codec.Writer{}
	w.U32(req)
	w.U8(0)
	w.U64(0)
	bl := codec.Begin(nil, codec.Header{Flags: codec.FlagCommand, Label: uint16(id)})
	bl.Add(1, w.B)
	bl.Add(2, rec)
	if err := p.send(bl.Finish()); err != nil {
		return bus.Result{Status: labels.StatusError}
	}
	select {
	case st := <-ch:
		return bus.Result{Status: st}
	case <-time.After(time.Second):
		return bus.Result{Status: labels.StatusError, Rec: []byte("panel did not answer")}
	}
}
