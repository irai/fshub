package navdb

import "fmt"

// The VHF COM band in kHz: 118.000 to 136.990, the top 8.33 kHz channel.
const (
	COMLoKHz = 118000
	COMHiKHz = 136990
)

// KHz returns a frequency in MHz as whole kHz, rounded to the nearest:
// 118.7 is 118700, and 118.0249999 (a float that missed 118.025) is 118025.
func KHz(mhz float64) int { return int(mhz*1000 + 0.5) }

// KHz returns the frequency in whole kHz.
func (f Frequency) KHz() int { return KHz(f.MHz) }

// COMKHz returns the frequency in kHz if it is in the VHF COM band, else 0.
func (f Frequency) COMKHz() int {
	if k := f.KHz(); k >= COMLoKHz && k <= COMHiKHz {
		return k
	}
	return 0
}

// FormatMHz formats a frequency in kHz as the GTN and GNC show it: two
// decimals unless the third is needed ("122.75", "118.025", "112.30").
// No frequency (0 or less) is "___.__".
func FormatMHz(khz int) string {
	switch {
	case khz <= 0:
		return "___.__"
	case khz%10 == 0:
		return fmt.Sprintf("%d.%02d", khz/1000, khz%1000/10)
	}
	return fmt.Sprintf("%d.%03d", khz/1000, khz%1000)
}
