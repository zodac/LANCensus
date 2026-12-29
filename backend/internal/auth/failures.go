package auth

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	failuresLogged = 5 // in each failurePeriod
	failurePeriod  = time.Minute
)

// failureLog logs the failed sign-ins that need no account, and only a few of them, as strangers could otherwise fill the log.
type failureLog struct {
	lock   sync.Mutex
	logged int
	since  time.Time
}

func (f *failureLog) log(ctx context.Context, level slog.Level, message string, details ...any) {
	f.lock.Lock()
	defer f.lock.Unlock()
	if now := time.Now(); now.Sub(f.since) >= failurePeriod {
		f.logged, f.since = 0, now
	}
	if f.logged == failuresLogged {
		return
	}
	slog.Log(ctx, level, message, details...)
	f.logged++
	if f.logged == failuresLogged {
		slog.WarnContext(ctx, "Too many failed sign-ins with the OIDC provider: further ones aren't logged for now",
			"until", f.since.Add(failurePeriod))
	}
}
