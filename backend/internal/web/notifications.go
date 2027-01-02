package web

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/store"
)

const testTimeout = 35 * time.Second

// notifications are the settings as an administrator sees them. The address can hold a password, so nobody else may, and it is never logged.
type notifications struct {
	URL          string         `json:"url"` // empty: notifications are off
	Tag          string         `json:"tag"`
	Events       []config.Event `json:"events"`
	OfflineHours int            `json:"offlineHours"`
}

func shown(n config.Notifications) notifications {
	return notifications(n)
}

func (a *API) getNotifications(r *http.Request) (int, any, error) {
	settings, err := a.Store.Notifications(r.Context())
	return http.StatusOK, shown(settings), err
}

func (a *API) editNotifications(r *http.Request) (int, any, error) {
	var body struct {
		URL          *string         `json:"url"`
		Tag          *string         `json:"tag"`
		Events       *[]config.Event `json:"events"`
		OfflineHours *int            `json:"offlineHours"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	settings, err := a.Store.UpdateNotifications(r.Context(), store.NotificationChanges(body))
	if err != nil {
		return 0, nil, err
	}
	logAction(r, "Changed the notification settings", "enabled", settings.URL != "", "addressChanged", body.URL != nil,
		"tag", settings.Tag, "events", settings.Events, "offlineHours", settings.OfflineHours)
	return http.StatusOK, shown(settings), nil
}

// testNotification sends a test with the address and tag of the request, which needn't be saved. What it leaves out is as saved.
func (a *API) testNotification(r *http.Request) (int, any, error) {
	var body struct {
		URL *string `json:"url"`
		Tag *string `json:"tag"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	settings, err := a.Store.Notifications(r.Context())
	if err != nil {
		return 0, nil, err
	}
	if body.URL != nil {
		settings.URL = strings.TrimSpace(*body.URL)
	}
	if body.Tag != nil {
		settings.Tag = strings.TrimSpace(*body.Tag)
	}
	if err = store.CheckNotifications(settings); err != nil {
		return 0, nil, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), testTimeout)
	defer cancel()
	if err := a.Notifier.Test(ctx, settings); errors.Is(err, notify.ErrOff) {
		return 0, nil, problem{http.StatusConflict, err.Error()}
	} else if err != nil {
		logFailure(r, "A test notification wasn't sent", "tag", settings.Tag, "error", err)
		// Not why, as that tells which services this machine can reach. Only the log does
		return 0, nil, problem{statusOtherFailed, "the test notification was unsuccessful, see the logs for more details"}
	}
	logAction(r, "Sent a test notification", "tag", settings.Tag)
	return http.StatusNoContent, nil, nil
}
