package xplaneudp

import (
	"context"
	"errors"
	"testing"
)

// On X-Plane's port the facade does not start while X-Plane runs on the
// same host: both would get the gateway's X-Plane traffic. The check stops
// Run before it binds or touches the bus.
func TestNotBesideXPlane(t *testing.T) {
	was := xplaneHere
	t.Cleanup(func() { xplaneHere = was })
	xplaneHere = func() bool { return true }
	if err := New("").Run(context.Background(), nil); !errors.Is(err, ErrXPlaneHere) {
		t.Fatalf("facade on :49000 beside X-Plane: %v", err)
	}
}
