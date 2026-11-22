package bridge

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/rand"
	"sync"
	"time"
)

// Frame layout (PROTOCOL.md §2).
const (
	frameHeader  = 28
	FramePayload = AreaSize - frameHeader
	frameVersion = 1
	flagACK      = 0x01

	retryAfter = 500 * time.Millisecond
	maxTries   = 10
	maxQueue   = 16
)

var frameMagic = []byte("FSHB")

var ErrTooLarge = errors.New("bridge: message too large")

// Link carries messages over a pair of client data areas: it splits them
// into frames, sends one frame at a time and waits for its ACK, resending
// after 500 ms and giving up after 10 tries. It is safe for concurrent use.
//
// send writes one AreaSize frame to the outgoing area. onMessage is called
// for each complete message, outside the link's lock (it may call Send).
type Link struct {
	mu        sync.Mutex
	send      func(frame []byte) error
	onMessage func(msg []byte)
	now       func() time.Time
	session   uint32

	// outbound
	txSeq     uint32
	nextMsgID uint32
	queue     [][]byte
	inFlight  bool
	curMsgID  uint32
	frag      int
	fragCount int
	waitSeq   uint32
	sentAt    time.Time
	tries     int

	// inbound
	haveRx    bool
	rxSession uint32
	lastRxSeq uint32
	rxActive  bool
	rxMsgID   uint32
	rxNext    int
	rxBuf     []byte

	frame [AreaSize]byte
}

// NewLink returns a link with a random session id.
func NewLink(send func(frame []byte) error, onMessage func(msg []byte)) *Link {
	s := rand.Uint32()
	if s == 0 {
		s = 1
	}
	return &Link{send: send, onMessage: onMessage, now: time.Now, session: s}
}

// Send queues msg. When the queue is full the oldest message not yet in
// flight is dropped.
func (l *Link) Send(msg []byte) error {
	if len(msg) > FramePayload*0xFFFF {
		return ErrTooLarge
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.queue) >= maxQueue {
		i := 0
		if l.inFlight {
			i = 1
		}
		if i < len(l.queue) {
			l.queue = append(l.queue[:i], l.queue[i+1:]...)
		}
	}
	l.queue = append(l.queue, bytes.Clone(msg))
	return l.pump()
}

// Pending reports how many messages are queued or in flight.
func (l *Link) Pending() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.queue)
}

func (l *Link) header(flags uint8, frag, count, plen int, seq, ack, msgID uint32) {
	f := l.frame[:]
	copy(f, frameMagic)
	f[4] = frameVersion
	f[5] = flags
	binary.LittleEndian.PutUint16(f[6:], uint16(frag))
	binary.LittleEndian.PutUint16(f[8:], uint16(count))
	binary.LittleEndian.PutUint16(f[10:], uint16(plen))
	binary.LittleEndian.PutUint32(f[12:], l.session)
	binary.LittleEndian.PutUint32(f[16:], seq)
	binary.LittleEndian.PutUint32(f[20:], ack)
	binary.LittleEndian.PutUint32(f[24:], msgID)
}

func (l *Link) sendCurrent() error {
	msg := l.queue[0]
	off := l.frag * FramePayload
	n := min(len(msg)-off, FramePayload)
	clear(l.frame[:])
	l.header(0, l.frag, l.fragCount, n, l.waitSeq, 0, l.curMsgID)
	copy(l.frame[frameHeader:], msg[off:off+n])
	l.sentAt = l.now()
	l.tries++
	return l.send(l.frame[:])
}

func (l *Link) pump() error {
	if l.inFlight || len(l.queue) == 0 {
		return nil
	}
	msg := l.queue[0]
	l.inFlight = true
	l.nextMsgID++
	l.curMsgID = l.nextMsgID
	l.frag = 0
	l.fragCount = max(1, (len(msg)+FramePayload-1)/FramePayload)
	l.txSeq++
	l.waitSeq = l.txSeq
	l.tries = 0
	return l.sendCurrent()
}

func (l *Link) popFront() {
	l.queue = l.queue[1:]
	l.inFlight = false
}

func (l *Link) sendACK(seq uint32) error {
	clear(l.frame[:])
	l.header(flagACK, 0, 0, 0, 0, seq, 0)
	return l.send(l.frame[:])
}

func (l *Link) rxReset() {
	l.rxActive = false
	l.rxBuf = nil
	l.rxNext = 0
}

// Receive feeds one frame read from the incoming area.
func (l *Link) Receive(f []byte) error {
	if len(f) < frameHeader || !bytes.Equal(f[:4], frameMagic) || f[4] != frameVersion {
		return nil
	}
	flags := f[5]
	frag := int(binary.LittleEndian.Uint16(f[6:]))
	count := int(binary.LittleEndian.Uint16(f[8:]))
	plen := int(binary.LittleEndian.Uint16(f[10:]))
	session := binary.LittleEndian.Uint32(f[12:])
	seq := binary.LittleEndian.Uint32(f[16:])
	ack := binary.LittleEndian.Uint32(f[20:])
	msgID := binary.LittleEndian.Uint32(f[24:])

	l.mu.Lock()
	if flags&flagACK != 0 {
		var err error
		if l.inFlight && ack == l.waitSeq {
			l.frag++
			if l.frag >= l.fragCount {
				l.popFront()
				err = l.pump()
			} else {
				l.txSeq++
				l.waitSeq = l.txSeq
				l.tries = 0
				err = l.sendCurrent()
			}
		}
		l.mu.Unlock()
		return err
	}

	if plen > FramePayload || plen > len(f)-frameHeader || count == 0 || frag >= count {
		l.mu.Unlock()
		return nil
	}
	err := l.sendACK(seq)
	if !l.haveRx || session != l.rxSession {
		l.haveRx = true
		l.rxSession = session
		l.rxReset()
	} else if seq == l.lastRxSeq {
		l.mu.Unlock()
		return err // duplicate: our ACK was lost
	}
	l.lastRxSeq = seq

	if frag == 0 {
		l.rxReset()
		l.rxActive = true
		l.rxMsgID = msgID
	} else if !l.rxActive || msgID != l.rxMsgID || frag != l.rxNext {
		l.rxReset()
		l.mu.Unlock()
		return err
	}
	l.rxBuf = append(l.rxBuf, f[frameHeader:frameHeader+plen]...)
	l.rxNext++
	var done []byte
	if l.rxNext == count {
		done = l.rxBuf
		l.rxReset()
	}
	l.mu.Unlock()
	if done != nil && l.onMessage != nil {
		l.onMessage(done)
	}
	return err
}

// Tick resends the frame in flight when its ACK is overdue and drops the
// message after the last try. Call it every 100 ms or so.
func (l *Link) Tick() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.inFlight || l.now().Sub(l.sentAt) < retryAfter {
		return nil
	}
	if l.tries >= maxTries {
		l.popFront() // peer not listening
		return l.pump()
	}
	return l.sendCurrent()
}
