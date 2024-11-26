package controller

import (
	"strconv"

	"github.com/irai/fshub/fs"
)

func ToMsgEngines(number int, engine []fs.Engine) []string {
	msg := []string{
		"notification", "ENGINES",
		strconv.Itoa(len(engine)),
	}
	for _, e := range engine {
		msg = append(msg, strconv.FormatBool(e.FuelPump))
		msg = append(msg, strconv.FormatBool(e.AntiIce))
		msg = append(msg, strconv.FormatBool(e.FuelValve))
		msg = append(msg, strconv.Itoa(int(e.RPM)))
	}
	return msg
}
