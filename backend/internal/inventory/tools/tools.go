// Package tools has every inventory that LANCensus can read from. A new one is added here, and nowhere else.
package tools

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/inventory/homebox"
)

// all makes each tool from its address and key, by its ID.
var all = map[string]func(address, key string) *inventory.Inventory{
	homebox.ID: func(address, key string) *inventory.Inventory { return inventory.New(homebox.New(address, key)) },
}

// New returns the inventory that is set up.
func New(id, address, key string) (*inventory.Inventory, error) {
	newTool, ok := all[id]
	if !ok {
		return nil, fmt.Errorf("INVENTORY_TOOL: there is no %q, only: %s", id, strings.Join(slices.Sorted(maps.Keys(all)), ", "))
	}
	return newTool(address, key), nil
}
