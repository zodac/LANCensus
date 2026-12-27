package vendors

import (
	"bytes"
	"net"
	"testing"
)

func TestName(t *testing.T) {
	list := List("001122\tLarge\n0011223\tMedium\n001122334\tSmall\n")
	for address, want := range map[string]string{
		"00:11:22:00:00:00": "Large",
		"00:11:22:30:00:00": "Medium",
		"00:11:22:33:4F:FF": "Small",
		"02:11:22:33:44:55": "",
		"00:00:00:00:00:00": "",
	} {
		mac, err := net.ParseMAC(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := list.Name(mac).Line(); got != want {
			t.Errorf("%s: got %q, want %q", address, got, want)
		}
	}
}

func TestEmbeddedList(t *testing.T) {
	list, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Name(net.HardwareAddr{0x00, 0x11, 0x32, 1, 2, 3}).Line(); got != "Synology Incorporated" {
		t.Errorf("got %q", got)
	}
}

// The search needs the list to be sorted, and every line to end.
func TestEveryPrefixIsFound(t *testing.T) {
	list, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(list, []byte("\n")) {
		t.Fatal("the last line doesn't end")
	}
	count := 0
	for line := range bytes.Lines(list) {
		prefix, want, _ := bytes.Cut(bytes.TrimSuffix(line, []byte("\n")), []byte("\t"))
		if got, ok := list.find(string(prefix)); !ok || got != string(want) {
			t.Fatalf("%s: got %q, want %q", prefix, got, want)
		}
		count++
	}
	if count < 45_000 {
		t.Errorf("only %d prefixes", count)
	}
}
