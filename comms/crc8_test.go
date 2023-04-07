// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package crc8 implements the 8-bit cyclic redundancy check, or CRC-8,
// checksum. See http://en.wikipedia.org/wiki/Cyclic_redundancy_check for
// information.
package comms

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
		{name: "logdebug", args: args{tab: MakeTable(0x07), data: []byte{BeginMsg, 3, 7, 1, 1}}, want: 16},
		{name: "debug0", args: args{tab: MakeTable(0x07), data: []byte{BeginMsg, 3, 7, 1, 0}}, want: 23},
		{name: "simple1", args: args{tab: MakeTable(0x07), data: []byte{7, 1, 1}}, want: 4},
		{name: "panel", args: args{tab: MakeTable(0x07), data: []byte{BeginMsg, 1, 5}}, want: 193},
		{name: "numbers", args: args{tab: MakeTable(0x07), data: []byte{BeginMsg, 9, 1, 2, 3, 4, 5, 6, 7, 8, 9}}, want: 38},
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Checksum(tt.args.data, tt.args.tab); got != tt.want {
				t.Errorf("Checksum() = %v, want %v", got, tt.want)
			}
		})
	}
}
