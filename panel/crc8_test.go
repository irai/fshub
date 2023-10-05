// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package crc8 implements the 8-bit cyclic redundancy check, or CRC-8,
// checksum. See http://en.wikipedia.org/wiki/Cyclic_redundancy_check for
// information.
package panel

import "testing"

func TestChecksum(t *testing.T) {
	type args struct {
		data []byte
		tab  *Table
	}
	tests := []struct {
		name string
		args args
		want uint8
	}{
		{name: "logdebug", args: args{tab: MakeTable(0x07), data: []byte("switch,1,0")}, want: 35},
		{name: "switch", args: args{tab: MakeTable(0x07), data: []byte("switch,8,1,")}, want: 158},
		{name: "debug0", args: args{tab: MakeTable(0x07), data: []byte("log,debug")}, want: 187},
		{name: "panel", args: args{tab: MakeTable(0x07), data: []byte("panel,test.panel,0,1,2,3")}, want: 116},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Checksum(tt.args.data, tt.args.tab); got != tt.want {
				t.Errorf("Checksum() = %v, want %v", got, tt.want)
			}
		})
	}
}
