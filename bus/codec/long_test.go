package codec

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i * 7)
	}
	return b
}

// A long record carries a value of any length, between other records.
func TestLongRecord(t *testing.T) {
	for _, n := range []int{0, 1, MaxRecord - 1, MaxRecord, MaxRecord + 1, 2 * MaxRecord, 200 << 10} {
		val := pattern(n)
		b := AppendRecord(nil, 1, []byte("head"))
		b = AppendLong(b, 3, val)
		b = AppendRecord(b, 4, []byte("tail"))
		if !RecordsEnd(b) {
			t.Fatalf("%d bytes: records don't parse to the end", n)
		}
		got, ok := FindLong(b, 3)
		if !ok || !bytes.Equal(got, val) {
			t.Fatalf("%d bytes: got %d bytes, ok %v", n, len(got), ok)
		}
		if v, ok := FindRecord(b, 4); !ok || string(v) != "tail" {
			t.Fatalf("%d bytes: the record after it is %q %v", n, v, ok)
		}
		if n <= MaxRecord {
			// a short value is one ordinary record: an old reader reads it
			if v, ok := FindRecord(b, 3); !ok || !bytes.Equal(v, val) {
				t.Fatalf("%d bytes: not one record", n)
			}
		}
	}
	if _, ok := FindLong(AppendRecord(nil, 1, nil), 3); ok {
		t.Fatal("found a long record that is not there")
	}
}

// A value too long for a record is cut, and what follows still parses;
// before, its length wrapped and the bytes after it read as garbage.
func TestOversizeValueIsCut(t *testing.T) {
	val := pattern(MaxRecord + 10)
	b := AppendRecord(nil, 1, val)
	b = AppendRecord(b, 2, []byte("next"))
	if v, ok := FindRecord(b, 1); !ok || len(v) != MaxRecord {
		t.Fatalf("record is %d bytes", len(v))
	}
	if v, ok := FindRecord(b, 2); !ok || string(v) != "next" {
		t.Fatalf("next record %q %v", v, ok)
	}

	w := Writer{}
	w.Bytes(val)
	w.Str(string(val))
	w.U8(42)
	r := NewReader(w.B)
	if len(r.Bytes()) != MaxRecord || len(r.Str()) != MaxRecord || r.U8() != 42 {
		t.Fatal("fields after an oversize field don't read")
	}
}

// RecordsEnd finds the list an old writer made by letting a length wrap.
func TestRecordsEndFindsWrappedLength(t *testing.T) {
	val := pattern(MaxRecord + 100)
	var rh [4]byte
	binary.LittleEndian.PutUint16(rh[0:], 2)
	binary.LittleEndian.PutUint16(rh[2:], uint16(len(val))) // wraps to 99
	b := AppendRecord(nil, 1, []byte("head"))
	b = append(append(b, rh[:]...), val...)
	if RecordsEnd(b) {
		t.Fatal("a wrapped length looks whole")
	}
}
