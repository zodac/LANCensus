// Package vendors names the maker of a network card from its MAC address, using the IEEE's public list.
package vendors

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed" // for the list
	"fmt"
	"net"
	"strings"
)

// list holds a line for each prefix, made by .github/scripts/update_vendor_list.sh.
//
//go:embed vendors.txt.gz
var list []byte

// List looks up makers.
type List map[string]string

// Load unpacks the embedded list.
func Load() (List, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(list))
	if err != nil {
		return nil, fmt.Errorf("open the vendor list: %w", err)
	}
	names := List{}
	lines := bufio.NewScanner(unzipped)
	for lines.Scan() {
		prefix, name, _ := strings.Cut(lines.Text(), "\t")
		names[prefix] = name
	}
	if err = lines.Err(); err != nil {
		return nil, fmt.Errorf("read the vendor list: %w", err)
	}
	return names, nil
}

// Name returns the maker, or nothing if it isn't known. A block of addresses can be split into smaller ones, so the longest
// prefix wins. Addresses that devices make up for privacy have no maker.
func (l List) Name(mac net.HardwareAddr) string {
	digits := strings.ReplaceAll(mac.String(), ":", "")
	for _, length := range []int{9, 7, 6} {
		if len(digits) >= length {
			if name, ok := l[digits[:length]]; ok {
				return name
			}
		}
	}
	return ""
}
