package panel

// Table is the lookup table of a CRC-8 polynomial.
type Table [256]uint8

// MakeTable returns the table for the CRC-8 polynomial poly (MSB first,
// no reflection). CSV panels use 0x07. The table must not be modified.
func MakeTable(poly uint8) *Table {
	t := new(Table)
	for i := range t {
		crc := uint8(i)
		for j := 0; j < 8; j++ {
			if crc&0x80 != 0 {
				crc = crc<<1 ^ poly
			} else {
				crc <<= 1
			}
		}
		t[i] = crc
	}
	return t
}

// Checksum returns the CRC-8 of data, starting from 0, with table tab.
func Checksum(data []byte, tab *Table) uint8 {
	var crc uint8
	for _, v := range data {
		crc = tab[crc^v]
	}
	return crc
}
