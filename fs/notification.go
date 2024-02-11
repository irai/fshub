package fs

import "log/slog"

type Notification struct {
	notification map[string]map[string]notificationHolder
}

// create a notification object and initialize the notification map
var notificationSet = map[string]map[string]notificationHolder{
	"LANDING_GEAR":     {},
	"CORE_INSTRUMENTS": {},
	"ENGINES":          {},
	"AUTOPILOT":        {},
	"AIRCRAFT":         {},
	"RADIO":            {},
	"WEATHER":          {},
}

func NewNotification() *Notification {
	n := &Notification{}
	n.notification = notificationSet
	return n
}

type notificationHolder struct {
	id           string
	notification string
	f            func() error
}

func (h *Notification) register(id string, notification string, f func() error) error {
	set := h.notification[notification]
	if set == nil {
		return ErrInvalidNotification
	}

	if f == nil {
		slog.Debug("remove notification", "id", id, "notification", notification)
		delete(set, id+notification)
		return nil
	}
	slog.Debug("register notification", "id", id, "notification", notification)
	set[id+notification] = notificationHolder{id: id, notification: notification, f: f}
	h.notify(notification)
	return nil
}

func (h *Notification) notify(name string) {
	for _, e := range h.notification[name] {
		if err := e.f(); err != nil {
			slog.Error("notification failed", "error", err)
			delete(h.notification, e.id)
		}
	}
}
