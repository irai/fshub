package bus

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Default fsbus network addresses.
const (
	MulticastGroup = "239.70.83.1"
	BusPort        = 4570
)

// UDPConfig configures the real network transport.
type UDPConfig struct {
	Iface string // interface name; "" lets the OS choose
	Group string // multicast group (default MulticastGroup)
	Port  int    // multicast port (default BusPort)
	// NoMulticast skips joining the group (tests, or networks that block
	// it); peers are then found by the broadcast fallback.
	NoMulticast bool
}

// UDPNet is the fsbus transport on a LAN: multicast for signals and
// heartbeats, unicast UDP for commands and relay, TCP for requests.
type UDPNet struct {
	cfg      UDPConfig
	group    *net.UDPAddr
	mc       *net.UDPConn // multicast listener
	uc       *net.UDPConn // unicast socket (also sends multicast)
	bc       *net.UDPConn // broadcast listener (discovery fallback), may be nil
	ln       net.Listener // request server
	rx       chan Packet
	mu       sync.Mutex
	serve    func([]byte) []byte
	localIPs map[string]bool
	wireless bool
	closed   chan struct{}
	// broadcast fallback: peers found by "who's there", sent heartbeats by unicast
	extra map[string]time.Time

	// requests whose owner connects back (udpdial.go), under mu
	dial     func(ctx context.Context, to string) (net.Conn, error) // tests change it
	waiting  map[uint64]chan net.Conn                               // by token: requests waiting for the owner
	backFrom map[string]time.Time                                   // owners that last connected back
	served   map[uint64]time.Time                                   // tokens connected back to
}

func newUDPNet(cfg UDPConfig) *UDPNet {
	return &UDPNet{cfg: cfg, rx: make(chan Packet, 1024), localIPs: map[string]bool{}, closed: make(chan struct{}), extra: map[string]time.Time{},
		dial: dialTCP, waiting: map[uint64]chan net.Conn{}, backFrom: map[string]time.Time{}, served: map[uint64]time.Time{}}
}

// ListenUDP opens the transport.
func ListenUDP(cfg UDPConfig) (*UDPNet, error) {
	if cfg.Group == "" {
		cfg.Group = MulticastGroup
	}
	if cfg.Port == 0 {
		cfg.Port = BusPort
	}
	t := newUDPNet(cfg)
	t.group = &net.UDPAddr{IP: net.ParseIP(cfg.Group), Port: cfg.Port}
	// Use one interface for everything: the named one, else the one with
	// the default route. Hosts often have several (VPN, WSL, Wi-Fi and
	// Ethernet); letting the OS pick per socket sends multicast out of one
	// and listens on another.
	var ifi *net.Interface
	var ip net.IP
	var err error
	if cfg.Iface != "" {
		if ifi, err = net.InterfaceByName(cfg.Iface); err != nil {
			return nil, err
		}
		ip = ifaceIPv4(ifi)
	} else {
		ifi, ip = defaultRouteIface()
	}
	if ifi != nil {
		t.wireless = isWireless(ifi.Name)
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			t.localIPs[ipn.IP.String()] = true
		}
	}
	// Bound to the interface address, so multicast sent from it leaves by
	// that interface.
	if t.uc, err = net.ListenUDP("udp4", &net.UDPAddr{IP: ip}); err != nil {
		return nil, err
	}
	if ip != nil {
		setMulticastIf(t.uc, ip)
	}
	setBroadcast(t.uc)
	// broadcast listener for the discovery fallback (WHO)
	lc := net.ListenConfig{Control: reuseControl}
	if pc, err := lc.ListenPacket(context.Background(), "udp4", ":"+strconv.Itoa(cfg.Port)); err == nil {
		t.bc = pc.(*net.UDPConn)
		go t.read(t.bc)
	}
	if !cfg.NoMulticast {
		if t.mc, err = net.ListenMulticastUDP("udp4", ifi, t.group); err != nil {
			t.uc.Close()
			return nil, err
		}
		t.mc.SetReadBuffer(1 << 20)
		go t.read(t.mc)
	}
	if t.ln, err = net.Listen("tcp4", ":0"); err != nil {
		t.Close()
		return nil, err
	}
	go t.read(t.uc)
	go t.acceptLoop()
	return t, nil
}

func isWireless(name string) bool {
	n := strings.ToLower(name)
	for _, s := range []string{"wlan", "wlp", "wi-fi", "wifi", "wireless"} {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}

// defaultRouteIface returns the interface carrying the default route and
// its IPv4 address (nil, nil if there is none).
func defaultRouteIface() (*net.Interface, net.IP) {
	c, err := net.Dial("udp4", "192.0.2.1:9") // no packet is sent
	if err != nil {
		return nil, nil
	}
	defer c.Close()
	ip := c.LocalAddr().(*net.UDPAddr).IP
	ifs, _ := net.Interfaces()
	for i := range ifs {
		as, _ := ifs[i].Addrs()
		for _, a := range as {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.Equal(ip) {
				return &ifs[i], ip.To4()
			}
		}
	}
	return nil, nil
}

func ifaceIPv4(ifi *net.Interface) net.IP {
	as, _ := ifi.Addrs()
	for _, a := range as {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
			return ipn.IP.To4()
		}
	}
	return nil
}

func (t *UDPNet) read(c *net.UDPConn) {
	udpPort, _ := t.Ports()
	buf := make([]byte, 64*1024)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-t.closed:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if from.Port == int(udpPort) && t.localIPs[from.IP.String()] {
			continue // our own multicast looped back
		}
		p := Packet{From: from.String(), Data: append([]byte(nil), buf[:n]...)}
		select {
		case t.rx <- p:
		default:
		}
	}
}

func (t *UDPNet) Broadcast(b []byte) error {
	_, err := t.uc.WriteToUDP(b, t.group)
	t.mu.Lock()
	var extra []string
	for a, seen := range t.extra {
		if time.Since(seen) > unicastPeerTTL {
			delete(t.extra, a)
			continue
		}
		extra = append(extra, a)
	}
	t.mu.Unlock()
	for _, a := range extra {
		t.Unicast(a, b)
	}
	return err
}

// AddUnicastPeer makes Broadcast also send to addr (multicast fallback).
func (t *UDPNet) AddUnicastPeer(addr string) {
	t.mu.Lock()
	t.extra[addr] = time.Now()
	t.mu.Unlock()
}

// SendBroadcast sends to the IPv4 broadcast address on the bus port (the
// discovery fallback when multicast is blocked).
func (t *UDPNet) SendBroadcast(b []byte) error {
	_, err := t.uc.WriteToUDP(b, &net.UDPAddr{IP: net.IPv4bcast, Port: t.cfg.Port})
	return err
}

func (t *UDPNet) Unicast(to string, b []byte) error {
	a, err := net.ResolveUDPAddr("udp4", to)
	if err != nil {
		return err
	}
	_, err = t.uc.WriteToUDP(b, a)
	return err
}

func (t *UDPNet) Recv() <-chan Packet { return t.rx }

func (t *UDPNet) Ports() (uint16, uint16) {
	udp := uint16(t.uc.LocalAddr().(*net.UDPAddr).Port)
	var tcp uint16
	if t.ln != nil {
		tcp = uint16(t.ln.Addr().(*net.TCPAddr).Port)
	}
	return udp, tcp
}

func (t *UDPNet) PeerAddr(from string, udp, tcp uint16) (string, string) {
	host, _, err := net.SplitHostPort(from)
	if err != nil {
		return from, from
	}
	return net.JoinHostPort(host, strconv.Itoa(int(udp))), net.JoinHostPort(host, strconv.Itoa(int(tcp)))
}

func (t *UDPNet) Serve(fn func([]byte) []byte) {
	t.mu.Lock()
	t.serve = fn
	t.mu.Unlock()
}

func (t *UDPNet) acceptLoop() {
	for {
		c, err := t.ln.Accept()
		if err != nil {
			return
		}
		go t.handleConn(c)
	}
}

// handleConn answers the requests on c. A connection whose first message is
// an owner's hello goes to the request that waits for it instead.
func (t *UDPNet) handleConn(c net.Conn) {
	handed := false
	defer func() {
		if !handed {
			c.Close()
		}
	}()
	for first := true; ; first = false {
		c.SetDeadline(time.Now().Add(30 * time.Second))
		req, err := readMsg(c)
		if err != nil {
			return
		}
		if token, ok := parseHello(req); ok && first {
			handed = t.handOver(token, c)
			return
		}
		t.mu.Lock()
		fn := t.serve
		t.mu.Unlock()
		var resp []byte
		if fn != nil {
			resp = fn(req)
		}
		if err := writeMsg(c, resp); err != nil {
			return
		}
	}
}

func readMsg(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(h[:])
	if n > 64<<20 {
		return nil, errors.New("udpnet: message too large")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}

func writeMsg(w io.Writer, b []byte) error {
	var h [4]byte
	binary.LittleEndian.PutUint32(h[:], uint32(len(b)))
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	_, err := w.Write(b)
	return err
}

func (t *UDPNet) Request(ctx context.Context, to string, req []byte) ([]byte, error) {
	c, err := t.dial(ctx, to)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return exchange(ctx, c, req)
}

func (t *UDPNet) Wireless() bool { return t.wireless }

func (t *UDPNet) Close() error {
	select {
	case <-t.closed:
		return nil
	default:
		close(t.closed)
	}
	if t.mc != nil {
		t.mc.Close()
	}
	if t.uc != nil {
		t.uc.Close()
	}
	if t.bc != nil {
		t.bc.Close()
	}
	if t.ln != nil {
		t.ln.Close()
	}
	return nil
}
