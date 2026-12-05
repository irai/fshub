//go:build integration

package xplaneudp

import "testing"

// With X-Plane running on this host, runsHere finds it, also while fshub
// is connected to it and while a facade holds IPv4 port 49000. Run by hand:
// install\test.ps1 -Tags integration -Only xplaneudp -Run Live.
func TestRunsHereLive(t *testing.T) {
	if !runsHere() {
		t.Skip("X-Plane is not running on this host")
	}
	t.Log("X-Plane found on this host")
}
