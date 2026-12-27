// Package vendors names the maker of a network card from its MAC address, using the IEEE's public list.
package vendors

import (
	"bytes"
	"compress/gzip"
	_ "embed" // for the list
	"encoding/hex"
	"fmt"
	"io"
	"net"

	"github.com/zodac/LANCensus/internal/untrusted"
)

// list holds a sorted line for each prefix, made by .github/scripts/update_vendor_list.sh.
//
//go:embed vendors.txt.gz
var list []byte

// List looks up makers. It is the unpacked text itself: a line for each prefix, sorted, with a tab before the maker. A map of the 54,000
// prefixes would take about three times the memory.
type List []byte

// Load unpacks the embedded list.
func Load() (List, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(list))
	if err != nil {
		return nil, fmt.Errorf("open the vendor list: %w", err)
	}
	lines, err := io.ReadAll(unzipped)
	if err != nil {
		return nil, fmt.Errorf("read the vendor list: %w", err)
	}
	return bytes.Clone(lines), nil // without the room that reading it left at the end
}

// Name returns the maker, or nothing if it isn't known. A block of addresses can be split into smaller ones, so the longest
// prefix wins. Addresses that devices make up for privacy have no maker.
func (l List) Name(mac net.HardwareAddr) untrusted.Text {
	digits := hex.EncodeToString(mac)
	for _, length := range []int{9, 7, 6} {
		if len(digits) >= length {
			if name, ok := l.find(digits[:length]); ok {
				return untrusted.New(name)
			}
		}
	}
	return untrusted.Text{}
}

// find is a binary search. A tab sorts before every digit, so whole lines are in the order of their prefixes.
func (l List) find(prefix string) (string, bool) {
	wanted := []byte(prefix + "\t")
	low, high := 0, len(l) // both always at the start of a line, or at the end
	for low < high {
		middle := low + (high-low)/2
		start := low + bytes.LastIndexByte(l[low:middle], '\n') + 1
		length := bytes.IndexByte(l[start:], '\n') // every line has one
		if bytes.Compare(l[start:start+length], wanted) < 0 {
			low = start + length + 1
		} else {
			high = start
		}
	}
	line, _, _ := bytes.Cut(l[low:], []byte("\n"))
	name, ok := bytes.CutPrefix(line, wanted)
	return string(name), ok
}
