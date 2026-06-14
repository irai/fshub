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
		msg := append([]string{fs.ProtoNotification, fs.NotificationCoreInstruments}, pos.ToMsg()...)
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
		msg := append([]string{fs.ProtoNotification, fs.NotificationLandingGear}, lg.ToMsg()...)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing landing gear", "error", err)
			return err
		}
		return nil
	}
}

func toMsgEngines(engine []fs.Engine) []string {
	msg := []string{
		strconv.Itoa(len(engine)),
	}
	for _, e := range engine {
		msg = append(msg, strconv.FormatBool(e.FuelPump))
		msg = append(msg, strconv.FormatBool(e.AntiIce))
		msg = append(msg, strconv.FormatBool(e.FuelValve))
		msg = append(msg, strconv.Itoa(int(e.RPM)))
		msg = append(msg, strconv.FormatFloat(e.OilPressure, 'f', -1, 64))
		msg = append(msg, strconv.FormatFloat(e.OilTemperature, 'f', -1, 64))
		msg = append(msg, strconv.FormatFloat(e.FuelFlow, 'f', -1, 64))
		msg = append(msg, strconv.FormatFloat(e.EGT, 'f', -1, 64))
		msg = append(msg, strconv.FormatFloat(e.Vacuum, 'f', -1, 64))
	}
	return msg
}

func (h *Controller) handleEngineNotification(pnl *panel.Panel) func() error {
	return func() error {
		lg := h.fsHandler.GetEngines()
		msg := append([]string{fs.ProtoNotification, fs.NotificationEngine}, toMsgEngines(lg)...)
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
		msg := append([]string{fs.ProtoNotification, fs.NotificationAutoPilot}, a.ToMsg()...)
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
		msg := append([]string{fs.ProtoNotification, fs.NotificationRadio}, a.ToMsg()...)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing radio", "error", err)
			return err
		}
		return nil
	}
}

func (h *Controller) handleWeatherNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := h.fsHandler.GetWeather()
		msg := append([]string{fs.ProtoNotification, fs.NotificationWeather}, a.ToMsg()...)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing weather", "error", err)
			return err
		}
		return nil
	}
}

func (h *Controller) handleNavigationNotification(pnl *panel.Panel) func() error {
	return func() error {
		n := h.fsHandler.GetNavigation()
		msg := append([]string{fs.ProtoNotification, fs.NotificationNavigation}, n.ToMsg()...)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing navigation", "error", err)
			return err
		}
		return nil
	}
}

func (h *Controller) handleFlightPlanNotification(pnl *panel.Panel) func() error {
	return func() error {
		fp := h.fsHandler.GetFlightPlan()
		msg := append([]string{fs.ProtoNotification, fs.NotificationFlightPlan}, fp.ToMsg()...)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing flight plan", "error", err)
			return err
		}
		return nil
	}
}
