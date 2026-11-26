package bus

import "testing"

// A panel that picks another address after a clash keeps its objects
// findable under the new address.
func TestOwnedObjectsFollowAddress(t *testing.T) {
	in, _ := New(Config{InstanceID: 9, Transport: NewMemNet().Endpoint("a")})
	lp := &localPanel{key: "k", addr: 5, owned: map[string]*ownedObj{}}
	lp.port = &port{in: in, lp: lp}
	in.local = append(in.local, lp)
	lp.port.Objects().Put("thing", 1, []byte("x"))

	in.mu.Lock()
	in.pickAddrLocked(lp) // the lowest free address is 1
	in.mu.Unlock()
	if lp.addr == 5 {
		t.Fatal("address did not change")
	}
	if _, ok := lp.port.Objects().Get(lp.addr, "thing"); !ok {
		t.Fatalf("object not found under the new address %d", lp.addr)
	}
	if _, ok := lp.port.Objects().Get(5, "thing"); ok {
		t.Fatal("object still filed under the old address")
	}
	if o, _ := lp.port.Objects().Own("thing"); o.Owner != lp.addr {
		t.Fatalf("owner %d, want %d", o.Owner, lp.addr)
	}
}
