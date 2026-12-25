package monitor

import (
	"errors"
	"log/slog"
	"testing"
)

func TestFailuresAreLoggedOnce(t *testing.T) {
	logged := &lockedLog{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	defer slog.SetDefault(before)

	var f failures
	want := func(text string, count int) {
		t.Helper()
		if got := logged.count(text); got != count {
			t.Errorf("%s is in the log %d times, want %d:\n%s", text, got, count, logged.text.String())
		}
	}
	f.report("Broken", nil)
	want("msg=", 0)
	for range 3 {
		f.reportFor("eth0", "Broken", errors.New("refused"))
	}
	want("msg=Broken target=eth0 error=refused", 1)
	f.reportFor("eth1", "Broken", errors.New("refused"))
	want("msg=Broken target=eth1", 1)
	f.reportFor("eth0", "Broken", errors.New("timeout"))
	want("error=timeout", 1)
	f.reportFor("eth0", "Broken", nil)
	f.reportFor("eth0", "Broken", nil)
	want(`msg="This works again" was=Broken target=eth0`, 1)
	f.reportFor("eth0", "Broken", errors.New("timeout"))
	want("error=timeout", 2)
}
