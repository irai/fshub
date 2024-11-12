package simconnect

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
)

const (
	txHeaderLen = 16
	rxHeaderLen = 12
)

// Message provides access to the 12 byte simconnect header using a slice to prevent copying.
// simconnect fields are in little endian order so must be converted to host before use.
type Message []byte

func (m Message) Size() uint32  { return uint32(binary.LittleEndian.Uint32(m[:4])) }
func (m Message) Proto() uint32 { return uint32(binary.LittleEndian.Uint32(m[4:8])) }
func (m Message) Type() RECV_ID { return RECV_ID(binary.LittleEndian.Uint32(m[8:12])) & 0x0fffffff }
func (m Message) Data() []byte  { return m[rxHeaderLen:] }

func (m Message) String() string {
	return fmt.Sprintf("SimConnectMessage{Size: %d, ProtocolVersion: %d, Type: %d, dataLen %v, Data: %v}", m.Size(), m.Proto(), m.Type(), len(m.Data()), m.Data())
}

// ToString converts a null terminated C string to a go string
func ToString(cstr []byte) string {
	b, _, _ := bytes.Cut(cstr, []byte{0x00})
	return string(b)
}

// ToFloat64 converts a simconnect [8]byte to a float64
func ToFloat64(b []byte) float64 {
	return math.Float64frombits(binary.LittleEndian.Uint64(b[:]))
}

// ToUint32 converts a simconnect [4]byte to a uint32
func ToUint32(b []byte) uint32 {
	return binary.LittleEndian.Uint32(b[:])
}

// Bcd16ToRadioString converts a simconnect [2]byte bcd16 encoded value to a string
func Bcd16ToRadioString(bcd16 []byte) string {
	r := "1" +
		strconv.Itoa(int(bcd16[1]>>4)) +
		strconv.Itoa(int(bcd16[1]&0xf)) +
		"." +
		strconv.Itoa(int(bcd16[0]>>4)) +
		strconv.Itoa(int(bcd16[0]&0xf))
	return r
}

// Bcd16ToRadioString converts a simconnect [2]byte bcd16 encoded value to a string
func Bcd16ToString(bcd16 []byte) string {
	r :=
		strconv.Itoa(int(bcd16[1]>>4)) +
			strconv.Itoa(int(bcd16[1]&0xf)) +
			strconv.Itoa(int(bcd16[0]>>4)) +
			strconv.Itoa(int(bcd16[0]&0xf))
	return r
}

// StringToBcd16 converts a string to a BCD16 byte array.
// The input string should be exactly 4 digits long.
func StringToBcd16(s string) [4]byte {
	if len(s) > 4 {
		s = s[:4]
	}
	if len(s) < 4 {
		tmp := "0000"
		tmp = tmp[:4-len(s)] + s
		s = tmp
	}

	bcd16 := [4]byte{0, 0, 0, 0}
	for i := 0; i < 2; i++ {
		highNibble, _ := strconv.Atoi(string(s[i*2]))
		lowNibble, _ := strconv.Atoi(string(s[i*2+1]))
		bcd16[1-i] = byte((highNibble << 4) | lowNibble)
	}
	return bcd16
}

func FloatToBCD16(f float32) uint32 {
	s := strconv.Itoa(int(f))
	v := StringToBcd16(s)
	return binary.LittleEndian.Uint32(v[:])
}

func (m Message) setTxHeader(typeID uint32, packetID uint32) {
	binary.LittleEndian.PutUint32(m[:4], uint32(len(m)))          // 0 - int32 : total size in bytes of the packet (including header)
	binary.LittleEndian.PutUint32(m[4:8], protocol)               // 4 - int32 : protocol version. 0x05 for kittyhawk; 0x2 for FSX original; 0x3 for SP1, 0x4 for SP2
	binary.LittleEndian.PutUint32(m[8:12], (0xf0000000 | typeID)) // 8 - int32 : packet type ID. Each function of the library has a predefined type, usually numbered from 1 to 0x3F. The type is sent OR'ed with 0xF0000000 (unknown meaning).
	binary.LittleEndian.PutUint32(m[12:16], packetID)             // 12 - int32 : each packet has an unique identifier, which is used to identify erroneous requests when the server sends back an exception. Generally a sequence number.
}

func putString256(buf []byte, str string) {
	copy(buf, str)
	for i := len(str); i < 256; i++ {
		buf[i] = 0
	}
}
