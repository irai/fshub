package bus

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"time"
)

// Timing of a request's connection (RequestBack).
const (
	// dialBackAfter is how long connecting may take before the owner is
	// asked to connect back; on a LAN it takes milliseconds.
	dialBackAfter = 300 * time.Millisecond
	// dialBackEvery is how often it is asked again: the datagram may be lost.
	dialBackEvery = 500 * time.Millisecond
	// connectWait is how long either may take before the request fails.
	connectWait = 5 * time.Second
	// dialBackKeep is how long a host that connected back is asked at once
	// for the next request.
	dialBackKeep = time.Minute
)

// helloMagic starts the first message on a connection made by DialBack; the
// token follows. A request starts with a record tag, 1, so it can't be
// taken for one.
const helloMagic = "FSBK"

func helloMsg(token uint64) []byte {
	return binary.LittleEndian.AppendUint64([]byte(helloMagic), token)
}

func parseHello(b []byte) (token uint64, ok bool) {
	if len(b) != len(helloMagic)+8 || string(b[:len(helloMagic)]) != helloMagic {
		return 0, false
	}
	return binary.LittleEndian.Uint64(b[len(helloMagic):]), true
}

func dialTCP(ctx context.Context, to string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp4", to)
}

// RequestBack implements dialBacker.
func (t *UDPNet) RequestBack(ctx context.Context, to string, req []byte, ask func(token uint64)) ([]byte, error) {
	c, err := t.connect(ctx, to, ask)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return exchange(ctx, c, req)
}

// connect returns a connection to the owner at to: the one made here, or
// the one the owner makes when asked, whichever is there first.
func (t *UDPNet) connect(ctx context.Context, to string, ask func(token uint64)) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, connectWait)
	defer cancel() // ends the dial still under way

	token := randomID()
	back := make(chan net.Conn, 1)
	t.mu.Lock()
	t.waiting[token] = back
	wait := dialBackAfter
	if time.Since(t.backFrom[to]) < dialBackKeep {
		wait = 0
	}
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.waiting, token)
		t.mu.Unlock()
		select { // one that came too late
		case c := <-back:
			c.Close()
		default:
		}
	}()

	type dialed struct {
		c   net.Conn
		err error
	}
	direct := make(chan dialed, 1)
	go func() {
		c, err := t.dial(ctx, to)
		direct <- dialed{c, err}
	}()
	pending := direct // nil once it has answered
	defer func() {
		if pending != nil {
			go func() {
				if d := <-direct; d.c != nil {
					d.c.Close()
				}
			}()
		}
	}()

	var dialErr error
	tm := time.NewTimer(wait)
	defer tm.Stop()
	for {
		select {
		case d := <-pending:
			pending = nil
			if d.err == nil {
				return d.c, nil
			}
			dialErr = d.err
			tm.Reset(0)
		case c := <-back:
			t.mu.Lock()
			t.backFrom[to] = time.Now()
			t.mu.Unlock()
			return c, nil
		case <-tm.C:
			ask(token)
			tm.Reset(dialBackEvery)
		case <-ctx.Done():
			if dialErr == nil {
				dialErr = ctx.Err()
			}
			return nil, dialErr
		}
	}
}

// DialBack implements dialBacker. The requester asks several times, so a
// token already being served is left alone.
func (t *UDPNet) DialBack(to string, token uint64) {
	t.mu.Lock()
	for k, at := range t.served {
		if time.Since(at) > 2*connectWait {
			delete(t.served, k)
		}
	}
	_, busy := t.served[token]
	if !busy {
		t.served[token] = time.Now()
	}
	t.mu.Unlock()
	if busy {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), connectWait)
	defer cancel()
	c, err := t.dial(ctx, to)
	if err == nil {
		c.SetDeadline(time.Now().Add(connectWait))
		if err = writeMsg(c, helloMsg(token)); err != nil {
			c.Close()
		}
	}
	if err != nil {
		t.mu.Lock()
		delete(t.served, token) // it may ask again
		t.mu.Unlock()
		return
	}
	t.handleConn(c)
}

// handOver gives a connection made by an owner to the request that waits
// for it.
func (t *UDPNet) handOver(token uint64, c net.Conn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	ch := t.waiting[token]
	if ch == nil {
		return false
	}
	delete(t.waiting, token)
	ch <- c // has room: a token is handed over once
	return true
}

// exchange sends a request on c and reads the answer.
func exchange(ctx context.Context, c net.Conn, req []byte) ([]byte, error) {
	dl, ok := ctx.Deadline()
	if !ok {
		dl = time.Now().Add(5 * time.Second)
	}
	c.SetDeadline(dl)
	if err := writeMsg(c, req); err != nil {
		return nil, err
	}
	b, err := readMsg(c)
	if err != nil && ctx.Err() != nil {
		return nil, errors.Join(ctx.Err(), err)
	}
	return b, err
}
