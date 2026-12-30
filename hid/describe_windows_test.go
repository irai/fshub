package hid

import "fmt"

func describe(d *Device) string {
	c := d.caps
	return fmt.Sprintf("usage %x:%x, report lengths in %d out %d feature %d, button caps %d, value caps %d",
		c.UsagePage, c.Usage, c.Input, c.Output, c.Feature, c.inButtons, c.inValues)
}
