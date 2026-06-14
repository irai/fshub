package fs

import "log/slog"

type Notification struct {
	notification map[string]map[string]notificationHolder
}

// create a notification object and initialize the notification map
var notificationSet = map[string]map[string]notificationHolder{
	NotificationLandingGear:     {},
	NotificationCoreInstruments: {},
	NotificationEngine:          {},
	NotificationAutoPilot:       {},
	NotificationAircraft:        {},
	NotificationRadio:           {},
	NotificationWeather:         {},
	NotificationNavigation:      {},
	NotificationFlightPlan:      {},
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

func (h *Notification) Register(id string, notification string, f func() error) error {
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
	h.Notify(notification)
	return nil
}

func (h *Notification) Notify(name string) {
	handlers := h.notification[name]
	for _, e := range handlers {
		if err := e.f(); err != nil {
			slog.Error("notification failed", "error", err, "notification", name, "id", e.id)
			delete(h.notification[name], e.id+e.notification)
		}
	}
}
