package codec

import (
	"bytes"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	h := Header{Flags: FlagCommand, Status: FailureWarning, Priority: 3, Label: 0x0220, Src: 42, Seq: 65000, Epoch: 7, ProtoMinor: 4}
	bl := Begin(nil, h)
	bl.Add(1, []byte{1, 2, 3})
	bl.Add(9, []byte("hello"))
	b := bl.Finish()

	f, rest, err := ParseFrame(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 0 {
		t.Fatalf("rest = %d bytes", len(rest))
	}
	h.Version, h.HeaderLen, h.Records = FrameVersion, HeaderLen, 2
	if f.Header != h {
		t.Fatalf("header = %+v, want %+v", f.Header, h)
	}
	if v, ok := f.Record(9); !ok || string(v) != "hello" {
		t.Fatalf("record 9 = %q %v", v, ok)
	}
	if _, ok := f.Record(5); ok {
		t.Fatal("record 5 found")
	}
}

func TestCANID(t *testing.T) {
	id := CANID(5, 0xBEEF, 0xA5)
	if id >= 1<<29 {
		t.Fatalf("id %x is wider than 29 bits", id)
	}
	p, l, s := SplitCANID(id)
	if p != 5 || l != 0xBEEF || s != 0xA5 {
		t.Fatalf("split = %d %x %x", p, l, s)
	}
}

func TestBatchedFrames(t *testing.T) {
	var b []byte
	for i := 0; i < 3; i++ {
		bl := Begin(b, Header{Label: uint16(i + 1), Src: 1})
		bl.Add(1, []byte{byte(i)})
		b = bl.Finish()
	}
	n := 0
	for len(b) > 0 {
		f, rest, err := ParseFrame(b)
		if err != nil {
			t.Fatal(err)
		}
		if f.Label != uint16(n+1) {
			t.Fatalf("frame %d label %d", n, f.Label)
		}
		b = rest
		n++
	}
	if n != 3 {
		t.Fatalf("frames = %d", n)
	}
}

// A later frame version may add header fields before the header length; a
// v1 reader skips them.
func TestLongerHeaderSkipped(t *testing.T) {
	bl := Begin(nil, Header{Label: 0x100, Src: 3})
	bl.Add(1, []byte{7})
	b := bl.Finish()
	// insert 6 unknown header bytes
	long := append([]byte{}, b[:HeaderLen]...)
	long = append(long, 0xEE, 0xEE, 0xEE, 0xEE, 0xEE, 0xEE)
	long = append(long, b[HeaderLen:]...)
	long[3] = HeaderLen + 6
	f, _, err := ParseFrame(long)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := f.Record(1); !ok || v[0] != 7 {
		t.Fatalf("record = %v %v", v, ok)
	}
}

func TestBadFrames(t *testing.T) {
	good := func() []byte {
		bl := Begin(nil, Header{Label: 1})
		bl.Add(1, []byte{1})
		return bl.Finish()
	}
	tests := []struct {
		name string
		mod  func(b []byte) []byte
		want error
	}{
		{"short", func(b []byte) []byte { return b[:10] }, ErrShort},
		{"magic", func(b []byte) []byte { b[0] = 'X'; return b }, ErrMagic},
		{"version", func(b []byte) []byte { b[2] = 2; return b }, ErrVersion},
		{"header len", func(b []byte) []byte { b[3] = 200; return b }, ErrHeader},
		{"record", func(b []byte) []byte { return b[:len(b)-1] }, ErrRecord},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := ParseFrame(tt.mod(good())); err != tt.want {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// Fields added at the end of a record are invisible to old readers, and a
// new reader of an old record sees zero values.
func TestAppendOnlyRecords(t *testing.T) {
	w := Writer{}
	w.U16(5)
	w.Str("abc")
	old := append([]byte{}, w.B...)
	w.F64(3.5) // a field added later
	w.Bool(true)

	r := NewReader(w.B) // old reader of a new record
	if r.U16() != 5 || r.Str() != "abc" {
		t.Fatal("old fields changed")
	}
	r = NewReader(old) // new reader of an old record
	r.U16()
	r.Str()
	if r.F64() != 0 || r.Bool() {
		t.Fatal("missing fields not zero")
	}
}

func FuzzParseFrame(f *testing.F) {
	bl := Begin(nil, Header{Label: 0x100, Src: 1})
	bl.Add(1, bytes.Repeat([]byte{1}, 20))
	f.Add(bl.Finish())
	f.Fuzz(func(t *testing.T, b []byte) {
		for len(b) > 0 {
			fr, rest, err := ParseFrame(b)
			if err != nil {
				return
			}
			body := fr.Body
			for len(body) > 0 {
				_, _, r, err := NextRecord(body)
				if err != nil {
					t.Fatalf("ParseFrame accepted a frame with a bad record")
				}
				body = r
			}
			b = rest
		}
	})
}
