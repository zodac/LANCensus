package monitor

import (
	"log/slog"
	"sync"
)

// failures remembers what goes wrong at every scan, so that the log has it once and not each time.
type failures struct {
	lock   sync.Mutex
	logged map[string]string // the error of each, by its message and target
}

// report logs an error when it begins and when it changes, and that it works again when there is none any more.
func (f *failures) report(message string, err error) {
	f.reportFor("", message, err)
}

// reportFor is report for one of several targets, which can fail independently.
func (f *failures) reportFor(target, message string, err error) {
	details := []any{}
	if target != "" {
		details = append(details, "target", target)
	}
	key := message + "\n" + target
	f.lock.Lock()
	defer f.lock.Unlock()
	last, failing := f.logged[key]
	switch {
	case err == nil && failing:
		delete(f.logged, key)
		slog.Info("This works again", append([]any{"was", message}, details...)...)
	case err != nil && (!failing || last != err.Error()):
		if f.logged == nil {
			f.logged = map[string]string{}
		}
		f.logged[key] = err.Error()
		slog.Error(message, append(details, "error", err)...)
	}
}
