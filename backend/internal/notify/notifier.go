package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/config"
)

// ErrOff means that there is no address to send to.
var ErrOff = errors.New("notifications are off: there is no Apprise address")

// deletedWait is how long to collect deleted devices, as the interface deletes several one by one.
const deletedWait = 5 * time.Second

// Notifier sends the notifications that the settings ask for. It reads those each time, as they can be changed in the app.
type Notifier struct {
	ctx      context.Context // the app's, as deleted devices are told about after their request ended
	settings func(ctx context.Context) (config.Notifications, error)
	appURL   string
	waits    []time.Duration // before each further attempt
	collect  time.Duration

	group   sync.WaitGroup
	lock    sync.Mutex
	deleted []Item
}

// New returns a Notifier. Its context ends when the app stops.
func New(ctx context.Context, settings func(ctx context.Context) (config.Notifications, error), appURL string) *Notifier {
	return &Notifier{
		ctx: ctx, settings: settings, appURL: appURL, collect: deletedWait,
		waits: []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute},
	}
}

// Wait waits for what Deleted left to send, once the app's context has ended.
func (n *Notifier) Wait() { n.group.Wait() }

// Notify sends a message if its event is wanted. It tries a few times, but not again once Apprise may have passed the message on to some of its
// services. It logs a final failure, and returns false if the message certainly reached nobody.
func (n *Notifier) Notify(ctx context.Context, event config.Event, m Message) bool {
	settings, err := n.settings(ctx)
	if err != nil {
		slog.Error("A notification wasn't sent", "event", event, "error", err)
		return false
	}
	if !settings.Wants(event) {
		return true
	}
	for attempt := 0; ; attempt++ {
		err = send(ctx, settings, m, n.appURL)
		if err == nil {
			return true
		}
		if errors.Is(err, errMaybeSent) {
			slog.Error("A notification wasn't sent to every service", "event", event, "title", m.Title, "error", err)
			return true
		}
		if attempt == len(n.waits) || ctx.Err() != nil {
			slog.Error("A notification wasn't sent", "event", event, "title", m.Title, "error", err)
			return false
		}
		slog.Warn("A notification failed, trying again", "event", event, "wait", n.waits[attempt], "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(n.waits[attempt]):
		}
	}
}

// Test sends a message once, whatever the events are. The settings needn't be the saved ones, so that they can be tried first.
func (n *Notifier) Test(ctx context.Context, settings config.Notifications) error {
	if settings.URL == "" {
		return ErrOff
	}
	return send(ctx, settings, Message{
		Kind: Info, Title: "LANCensus test", Text: "Notifications from LANCensus work.",
		Items: []Item{{Name: "Example device", Details: []Detail{{Label: "IP", Value: "192.0.2.1"}, {Label: "MAC", Value: "00:00:5E:00:53:01"}}}},
	}, n.appURL)
}

// Deleted tells about a deleted device, together with those that are deleted right after it.
func (n *Notifier) Deleted(item Item) {
	n.lock.Lock()
	defer n.lock.Unlock()
	n.deleted = append(n.deleted, item)
	if len(n.deleted) > 1 {
		return // the first one's message takes it along
	}
	n.group.Go(func() {
		select {
		case <-n.ctx.Done():
		case <-time.After(n.collect):
		}
		n.lock.Lock()
		items := n.deleted
		n.deleted = nil
		n.lock.Unlock()
		m := Message{Kind: Info, Title: items[0].Name + " was deleted", Items: items}
		if len(items) > 1 {
			m.Title = fmt.Sprintf("%d devices were deleted", len(items))
		}
		n.Notify(n.ctx, config.EventDeleted, m)
	})
}
