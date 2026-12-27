package main

import (
	"reflect"
	"testing"

	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/monitor"
)

func TestDevicesAreOnlyAskedForNamesIfThatIsOn(t *testing.T) {
	pointer := func(function any) uintptr { return reflect.ValueOf(function).Pointer() }
	if got := scanOptions(config.Config{}).Lookup; pointer(got) != pointer(monitor.DNSName) {
		t.Error("mDNS is used although it is off")
	}
	if got := scanOptions(config.Config{NamesAtOnce: 5}).NamesAtOnce; got != 5 {
		t.Errorf("%d devices are asked at once, want 5", got)
	}
	if got := scanOptions(config.Config{MDNSNames: true}).Lookup; pointer(got) != pointer(monitor.DNSOrMDNSName) {
		t.Error("mDNS isn't used although it is on")
	}
}
