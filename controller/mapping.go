package controller

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panel"
)

// processSetIndexAction processes a set msg.
func processSetIndexAction(handler fs.FlightSimulatorInterface, pnl *panel.Panel, msg []string) (err error) {
	index := uint32(0)
	value := float64(0)

	switch strings.ToUpper(msg[0]) {
	case "SET_N":
		//set_n messages contain at 4 fields
		// msg[0] = "set_n"
		// msg[1] = flight simulator variable
		// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
		// msg[3] = value
		if len(msg) != 4 {
			return ErrMsgInvalid
		}
		if v, err := strconv.Atoi(msg[2]); err == nil {
			index = uint32(v)
		}
		if index > 4 {
			index = 0
		}
		value, err = strconv.ParseFloat(msg[3], 32)
		if err != nil {
			return err
		}
	case "SET":
		// set messages contain 3 fields
		// msg[0] = "set"
		// msg[1] = flight simulator variable
		// msg[2] = value
		if len(msg) != 3 {
			return ErrMsgInvalid
		}
		value, err = strconv.ParseFloat(msg[2], 32)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("%w: invalid action [%s]", ErrMsgInvalid, msg[0])
	}

	variable := fs.FindVariable(msg[1])
	if variable == fs.InvalidVariable {
		return fmt.Errorf("%w: invalid variable name [%s]", ErrMsgInvalid, msg[1])
	}
	slog.Debug("set", "panel", pnl.Name, "variable", variable.Name, "index", index, "value", value)
	return handler.FSSet(variable, index, float32(value))
}

// processIncIndexAction processes a inc msg.
func processIncIndexAction(handler fs.FlightSimulatorInterface, pnl *panel.Panel, msg []string) (err error) {
	index := uint32(0)
	value := float64(0)
	switch strings.ToUpper(msg[0]) {
	case "INC_N":
		//set_n messages contain at 4 fields
		// msg[0] = "inc_n"
		// msg[1] = flight simulator variable
		// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
		// msg[3] = value
		if len(msg) != 4 {
			return ErrMsgInvalid
		}
		if v, err := strconv.Atoi(msg[2]); err == nil {
			index = uint32(v)
		}
		if index > 4 {
			index = 0
		}
		value, err = strconv.ParseFloat(msg[3], 32)
		if err != nil {
			return err
		}
	case "INC":
		// set messages contain 3 fields
		// msg[0] = "inc"
		// msg[1] = flight simulator variable
		// msg[2] = value
		if len(msg) != 3 {
			return ErrMsgInvalid
		}
		value, err = strconv.ParseFloat(msg[2], 32)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("%w: invalid action [%s]", ErrMsgInvalid, msg[0])
	}

	variable := fs.FindVariable(msg[1])
	if variable == fs.InvalidVariable {
		return fmt.Errorf("%w: invalid variable name [%s]", ErrMsgInvalid, msg[1])
	}
	slog.Debug("increase", "panel", pnl.Name, "variable", variable.Name, "index", index, "value", value)

	return handler.FSInc(variable, index, float32(value))
}
