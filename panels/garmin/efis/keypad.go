package efis

import (
	"image"
	"strconv"
	"strings"
)

// KeypadEntry is what a numeric keypad has entered (TXi PG 3-13 and the
// trainer; GI 275 PG 1.3, "Data Entry"): the text typed, and whether it is
// still the value the keypad opened on, highlighted, which the first key
// typed replaces.
type KeypadEntry struct {
	Text  string
	Fresh bool
}

// KeypadRules are how a keypad's field takes keys.
type KeypadRules struct {
	Digits int  // the most digits the field holds
	Signed bool // +/- works
	// Roll: a digit typed into a full field comes in at the right and
	// pushes the first one out (GI 275). Without it the digit is refused
	// (TXi).
	Roll bool
}

// NewKeypadEntry is a keypad opened on text: fresh, so the first key
// replaces it.
func NewKeypadEntry(text string) KeypadEntry { return KeypadEntry{Text: text, Fresh: true} }

// Press takes a key: a digit or "00", ".", "+/-" or "BKSP". +/- keeps the
// value it opened on; every other key replaces it.
func (e *KeypadEntry) Press(key string, r KeypadRules) {
	t := e.Text
	if e.Fresh && key != "+/-" {
		t = ""
	}
	e.Fresh = false
	switch key {
	case "BKSP":
		if t != "" {
			t = t[:len(t)-1]
		}
	case "+/-":
		switch {
		case !r.Signed:
		case strings.HasPrefix(t, "-"):
			t = t[1:]
		case t != "" && t != "0":
			t = "-" + t
		}
	case ".":
		if !strings.Contains(t, ".") {
			t += "."
		}
	default:
		sign, body := "", t
		if strings.HasPrefix(body, "-") {
			sign, body = "-", body[1:]
		}
		if body == "0" {
			body = "" // a leading zero gives way
		}
		if n := digits(body) + len(key); n > r.Digits {
			if !r.Roll {
				return
			}
			body = body[min(len(body), n-r.Digits):]
		}
		t = sign + body + key
	}
	e.Text = t
}

// Value is the number entered; ok is false when there is none.
func (e KeypadEntry) Value() (float64, bool) {
	v, err := strconv.ParseFloat(e.Text, 64)
	return v, e.Text != "" && err == nil
}

// digits counts the digits in s.
func digits(s string) int {
	n := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n++
		}
	}
	return n
}

// KeypadKeyAt returns the key of a keypad of round keys under pt: 1 to 9
// in rows 0 to 2, then left, 0 and right in row 3 ("" for no key there).
// centre gives the centre of the key in row r, column k, and radius their
// size.
func KeypadKeyAt(pt image.Point, centre func(r, k int) (int, int), radius int, left, right string) string {
	for r := 0; r < 4; r++ {
		for k := 0; k < 3; k++ {
			x, y := centre(r, k)
			if (pt.X-x)*(pt.X-x)+(pt.Y-y)*(pt.Y-y) > radius*radius {
				continue
			}
			if r < 3 {
				return strconv.Itoa(r*3 + k + 1)
			}
			return [3]string{left, "0", right}[k]
		}
	}
	return ""
}
