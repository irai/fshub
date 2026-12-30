package hid

import (
	"bytes"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestLiveCapture logs what a real device sends, for writing down a new
// device's controls. It runs only when asked, for example
//
//	$env:HID_CAPTURE="294b:1901"; $env:HID_SECONDS="60"; go test ./hid -run TestLiveCapture -v
//
// It only reads: it sends nothing to the device.
func TestLiveCapture(t *testing.T) {
	id := os.Getenv("HID_CAPTURE")
	if len(id) != 9 {
		t.Skip("set HID_CAPTURE to a vendor:product id")
	}
	vid, _ := strconv.ParseUint(id[:4], 16, 16)
	pid, _ := strconv.ParseUint(id[5:], 16, 16)
	list, err := List(uint16(vid), uint16(pid))
	if err != nil || len(list) == 0 {
		t.Fatalf("devices %v, error %v", list, err)
	}
	info, err := Describe(list[0])
	t.Logf("product %q, has a serial number: %v, error %v", info.Product, info.Serial != "", err)
	d, err := Open(list[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s", describe(d))
	secs, _ := strconv.Atoi(os.Getenv("HID_SECONDS"))
	time.AfterFunc(time.Duration(secs)*time.Second, func() { d.Close() })
	start, last, n := time.Now(), []byte(nil), 0
	for {
		b := make([]byte, 256)
		k, err := d.Read(b)
		if err != nil {
			t.Logf("%d reports; ended: %v", n, err)
			return
		}
		n++
		if b = b[:k]; !bytes.Equal(b, last) {
			t.Logf("%7.2f % x", time.Since(start).Seconds(), b)
			last = b
		}
	}
}
