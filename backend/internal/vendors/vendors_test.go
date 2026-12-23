package vendors

import (
	"net"
	"testing"
)

func TestName(t *testing.T) {
	list := List{"001122": "Large", "0011223": "Medium", "001122334": "Small"}
	for address, want := range map[string]string{
		"00:11:22:00:00:00": "Large",
		"00:11:22:30:00:00": "Medium",
		"00:11:22:33:4F:FF": "Small",
		"02:11:22:33:44:55": "",
	} {
		mac, err := net.ParseMAC(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := list.Name(mac); got != want {
			t.Errorf("%s: got %q, want %q", address, got, want)
		}
	}
}

func TestEmbeddedList(t *testing.T) {
	list, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Name(net.HardwareAddr{0x00, 0x11, 0x32, 1, 2, 3}); got != "Synology Incorporated" {
		t.Errorf("got %q", got)
	}
}
