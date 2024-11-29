package controller

import (
	"log/slog"
	"strconv"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panel"
)

func (h *Controller) handleCoreInstrumentsNotification(pnl *panel.Panel) func() error {
	return func() error {
		pos := h.fsHandler.GetCoreInstruments()
		msg := pos.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing position", "error", err)
			return err
		}
		return nil
	}
}

func (h *Controller) handleLandingGearNotification(pnl *panel.Panel) func() error {
	return func() error {
		slog.Debug("landing gear notification")
		lg := h.fsHandler.GetLandingGear()
		msg := lg.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing landing gear", "error", err)
			return err
		}
		return nil
	}
}

func toMsgEngines(engine []fs.Engine) []string {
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

func (h *Controller) handleEngineNotification(pnl *panel.Panel) func() error {
	return func() error {
		lg := h.fsHandler.GetEngines()
		msg := toMsgEngines(lg)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing landing gear", "error", err)
			return err
		}
		return nil
	}
}

func (h *Controller) handleAutopilotNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := h.fsHandler.GetAutopilot()
		msg := a.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing autopilot", "error", err)
			return err
		}
		return nil
	}
}

func (h *Controller) handleRadioNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := h.fsHandler.GetRadio()
		msg := a.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing autopilot", "error", err)
			return err
		}
		return nil
	}
}

func (h *Controller) handleWeatherNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := h.fsHandler.GetWeather()
		msg := a.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing weather", "error", err)
			return err
		}
		return nil
	}
}
