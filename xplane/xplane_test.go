//go:build xplane

package xplane

import "testing"

/***
import (
	"bytes"
	"encoding/hex"
	"fmt"
	"testing"
	"time"
)

func mustHex(b []byte) []byte {
	b = bytes.ReplaceAll(b, []byte{' '}, nil)
	n, err := hex.Decode(b, b)
	if err != nil {
		panic(err)
	}
	return b[:n]
}

// 192.168.1.127.53749 > 192.168.1.255.49002: [udp sum ok] UDP, length 41
var testData17 = mustHex([]byte(
	`                              4441 5441` + //  .......j.1.2DATA
		`2a11 0000 00fb cf5e 3e52 0c3e 3ea5 a148` + //  *......^>R.>>..H
		`4214 9a28 4230 3030 3030 3030 3030 3030` + //  B..(B00000000000
		`3030 3030 30                           `)) //  00000

// 192.168.1.127.53749 > 192.168.1.255.49002: [udp sum ok] UDP, length 41
var testData20 = mustHex([]byte(
	`                              4441 5441` + //  .......j.1..DATA
		`2a14 0000 0021 d50b c28c 840a 43df 0b58` + //  *....!......C..X
		`41de 0b58 4130 3030 3030 3030 3030 3030` + //  A..XA00000000000
		`3030 3030 30                           `)) //  00000

func TestDecodeDATA20(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		wantN int
	}{
		{name: "data20", data: testData20, wantN: 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decodeXplaneDataPacket(tt.data)
			if len(got) != tt.wantN {
				t.Errorf("DecodePacket() = %v, want %v", got, tt.wantN)
			}
			a := createDataPacket20(got["latitude"],
				got["longitude"], got["altitude MSL"], got["altitude AGL"], 0, 0)
			if !bytes.Equal(tt.data, a) {
				t.Errorf("DecodePacket() = \ngot  %v len=%d, \nwant %v len = %d", a, len(a), tt.data, len(tt.data))
			}
		})
	}
}

func TestDecodeDATA17(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		wantN int
	}{
		{name: "data17", data: testData17, wantN: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decodeXplaneDataPacket(tt.data)
			if len(got) != tt.wantN {
				t.Errorf("DecodePacket() = %v, want %v", got, tt.wantN)
			}
			a := createDataPacket17(got["pitch"],
				got["roll"], got["heading true"], got["heading mag"])
			if !bytes.Equal(tt.data, a) {
				t.Error(got)
				t.Errorf("DecodePacket() = \ngot  %v len=%d, \nwant %v len = %d", a, len(a), tt.data, len(tt.data))
			}
		})
	}
}

// 192.168.1.127.53750 > 192.168.1.255.49000: [udp sum ok] UDP, length 69
var testRPOS = mustHex([]byte(
	`                              5250 4f53` + //  .......h.Ms.RPOS
		`3478 e925 7d91 5061 4089 f491 20a4 7a41` + //  4x.%}.Pa@.....zA
		`c0e6 dc31 a675 7610 4008 b283 4015 da5e` + //  ...1.uv.@...@..^
		`3ee2 a148 421b 8950 3e91 bd68 3a43 c686` + //  >..HB..P>..h:C..
		`bb60 1e80 3a3b 0699 377e a5a2 baa6 bf85` + //  .`..:;..7~......
		`37                                     `)) //  7

func TestIPAD(t *testing.T) {
	xplane, err := NewXplane12Handler()
	if err != nil {
		t.Errorf("NewXplane() = %v, want %v", err, "not zero")
		return
	}
	for i := 0; i < 10; i++ {
		fmt.Println("sending test data", i)
		_, _ = xplane.conn49000.Write(testRPOS)
		_, _ = xplane.conn.Write(testData20)
		_, _ = xplane.conn.Write(testData17)
		_, _ = xplane.conn.Write(testXGPS)
		_, _ = xplane.conn49707.Write(testBECN)
		time.Sleep(time.Millisecond * 500)
	}
}

func TestDecodeRPOS(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		wantN int
	}{
		{name: "rpos", data: testRPOS, wantN: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decodeXplaneRPOSResponse(tt.data)
			if (got == XplaneRPOSResponse{}) {
				t.Errorf("DecodePacket() = %v, want %v", got, tt.wantN)
				return
			}
			a := createRPOSPacket(got)
			if !bytes.Equal(tt.data, a) {
				t.Errorf("DecodePacket2() = \ngot  %v len=%d, \nwant %v len = %d", a, len(a), tt.data, len(tt.data))
			}

			// test agains the value in the other packets
			// they should all match in theory
			data20 := decodeXplaneDataPacket(testData20)
			if data20["latitude"] != float32(got.Latitude) {
				t.Errorf("DecodePacket(latidute) = %v, want %v", data20["latitude"], got.Latitude)
			}
			if data20["longitude"] != float32(got.Longitude) {
				t.Errorf("DecodePacket(longitude) = %v, want %v", data20["longitude"], got.Longitude)
			}
			// don't run this - different data
			if false && data20["altitude MSL"] != float32(got.ElevMSLMeters) {
				t.Errorf("DecodePacket(msl) = %v, want %v", data20["altitude MSL"], got.ElevMSLMeters)
			}
			// don't run this - different data
			if false && data20["altitude AGL"] != float32(got.ElevAGLMeters) {
				t.Errorf("DecodePacket(agl) = %v, want %v", data20["altitude AGL"], got.ElevAGLMeters)
				t.Errorf("DecodePacket(agl) = %v, want %+v", data20, got)
			}
			data17 := decodeXplaneDataPacket(testData17)
			if fmt.Sprintf("%.1f", data17["heading true"]) != fmt.Sprintf("%.1f", got.TrueHeading) {
				t.Errorf("DecodePacket(agl) = %v, want %v", data17["heading true"], got.TrueHeading)
			}
		})
	}
}

// 192.168.1.127.53749 > 192.168.1.255.49002: [udp sum ok] UDP, length 36
var testXGPS = mustHex([]byte(
	`                              5847 5053 ` + // .......j.,!.XGPS
		`322c 3133 382e 3531 3738 2c2d 3334 2e39 ` + // 2,138.5178,-34.9
		`3538 312c 342e 312c 3530 2e32 2c30 2e30 `)) // 581,4.1,50.2,0.0

func TestDecodeXGPS(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		wantN int
	}{
		{name: "rpos", data: testXGPS, wantN: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			latitude, longitude, ias, altitudeMSL, err := decodeXGPSPacket(tt.data)
			if err != nil {
				t.Errorf("DecodePacket() = %v, want %v", err, "not zero")
				return
			}
			a := createXGPSPacket(latitude, longitude, ias, altitudeMSL)
			if !bytes.Equal(tt.data, a) {
				t.Errorf("DecodePacket2() = \ngot  %x len=%d, \nwant %x len = %d", a, len(a), tt.data, len(tt.data))
			}

			// test agains the value in the other packets
			// they should all match in theory
			data20 := decodeXplaneDataPacket(testData20)
			if fmt.Sprintf("%.4f", data20["latitude"]) != fmt.Sprintf("%.4f", latitude) {
				t.Errorf("DecodePacket(latidute) = %v, want %v", data20["latitude"], latitude)
			}
			if fmt.Sprintf("%.4f", data20["longitude"]) != fmt.Sprintf("%.4f", longitude) {
				t.Errorf("DecodePacket(longitude) = %v, want %v", data20["longitude"], longitude)
			}
		})
	}
}

// 21:37:13.106982 IP (tos 0x0, ttl 1, id 9081, offset 0, flags [none], proto UDP (17), length 62)
// FB-corsair.mshome.net.49707 > 239.255.1.1.49707: UDP, length 34
var testBECN = mustHex([]byte(
	`                              4245 434e ` + // .....+.+.*KXBECN
		`0001 0201 0000 00b4 bd01 0001 0000 0068 ` + // ...............h
		`bf46 422d 434f 5253 4149 5200 72bf      `)) // .FB-CORSAIR.r.

func TestDecodeBECN(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		wantN int
	}{
		{name: "becn", data: testBECN, wantN: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hostname, port, err := decodeBECNPacket(tt.data)
			if err != nil {
				t.Errorf("DecodePacket() = %v, want %v", err, "not zero")
				return
			}
			fmt.Println("hostname", hostname, port)
			a := createBECNPacket(hostname, port)
			if !bytes.Equal(tt.data, a) {
				t.Errorf("DecodePacket2() = \ngot  %x len=%d, \nwant %x len = %d", a, len(a), tt.data, len(tt.data))
			}
		})
	}
}
***/

func TestXPlane12_sendDREF(t *testing.T) {
	type args struct {
		dataref string
		value   float32
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{name: "test", args: args{dataref: "sim/cockpit/autopilot/heading_mag", value: 90.0}, wantErr: false},
		{name: "parking brake", args: args{dataref: "sim/flightmodel/controls/parkbrake", value: 0}, wantErr: false},
	}

	h, err := NewXplane12Handler()
	if err != nil {
		t.Errorf("NewXplane() = %v, want %v", err, "not zero")
		return
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.sendDREF(tt.args.dataref, tt.args.value); (err != nil) != tt.wantErr {
				t.Errorf("XPlane12.sendDREF() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
