package store

import (
	"errors"
	"slices"
	"testing"
)

func TestPortScanReplacesItsOwnRange(t *testing.T) {
	f := newFixture(t)
	id, _, err := f.AddDevice(t.Context(), macA, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.deviceOf(0, macA).PortScan; got != nil {
		t.Errorf("got %+v before any scan", got)
	}
	for i, step := range []struct {
		from, to   uint16
		open, want []uint16
	}{
		{from: 1, to: 1024, open: []uint16{}, want: []uint16{}},
		{from: 1, to: 1024, open: []uint16{443, 22}, want: []uint16{22, 443}},
		{from: 8080, to: 8080, open: []uint16{8080}, want: []uint16{22, 443, 8080}},
		{from: 22, to: 100, open: []uint16{80}, want: []uint16{80, 443, 8080}},
		{from: 1, to: 65535, open: []uint16{65535}, want: []uint16{65535}},
	} {
		if err = f.SavePortScan(t.Context(), id, PortScan{At: at(i), From: step.from, To: step.to, Open: step.open}); err != nil {
			t.Fatal(err)
		}
		got := f.deviceOf(i, macA).PortScan
		if got == nil || !got.At.Equal(at(i)) || got.From != step.from || got.To != step.to || got.Open == nil || !slices.Equal(got.Open, step.want) {
			t.Errorf("step %d: got %+v, want %v", i, got, step.want)
		}
	}
	if err = f.SavePortScan(t.Context(), id+1, PortScan{At: at(0), From: 1, To: 1, Open: []uint16{}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v for a device that doesn't exist", err)
	}
}
