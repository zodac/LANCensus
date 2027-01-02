package web

import (
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// whichPorts is what an agent can ask to scan.
type whichPorts struct {
	whichDevice

	All  bool   `json:"allDevices,omitempty" jsonschema:"true to scan every device that is online, instead of one"`
	From uint16 `json:"from,omitempty"       jsonschema:"the first port. 1 if left out"`
	To   uint16 `json:"to,omitempty"         jsonschema:"the last port. 65535 if left out"`
}

type portScanWait struct {
	Wait bool `json:"waitForEnd,omitempty" jsonschema:"true to wait up to 45 seconds for the end. Not for all devices, unless asked"`
}

// addPortScanTools adds the port scans in the background that the API has too.
func (a *API) addPortScanTools(server *mcp.Server) {
	addTool(server, "scan_ports", &mcp.ToolAnnotations{Title: "Scan ports", DestructiveHint: new(false), OpenWorldHint: new(false)},
		"Looks for open TCP ports on one device, by its name or its id, or on every device that is online. Only use it when the user asks for a "+
			"port scan, as get_device has the last one's result. Leave the range out for every port, unless the user gives one. It answers at "+
			"once, and the scan goes on by itself. For one device, then call port_scan_status with waitForEnd once to get the result. For all "+
			"devices, don't wait: tell the user that it has started, and that they can ask how far it is. Every port of one device can take 5 "+
			"minutes, and of all devices hours. Only one port scan can run at a time. Needs the administrator API key of LANCensus.",
		a.scanPortsForAgent)
	addTool(server, "port_scan_status", reads("See the port scan"),
		"How far the last port scan in the background is, and the open ports of every device that it has scanned so far, so that no other tool "+
			"is needed for those. saved is false for a device that wasn't online, whose result says nothing. It answers at once, unless "+
			"waitForEnd is true. If the scan is still running, tell the user how far it is, and ask again only when they "+
			"want to know.",
		func(r *http.Request, in portScanWait) (any, error) {
			if in.Wait {
				return a.portScanReport(r, longestWait)
			}
			return a.portScanReport(r, 0)
		})
	addTool(server, "stop_port_scan",
		&mcp.ToolAnnotations{Title: "Stop the port scan", IdempotentHint: true, DestructiveHint: new(false), OpenWorldHint: new(false)},
		"Stops the port scan in the background. Devices that were already scanned keep their results. Only use it when the user asks. "+
			"Needs the administrator API key of LANCensus.",
		func(r *http.Request, _ struct{}) (any, error) {
			if !isAdmin(r) {
				return notAllowed("Not stopped: " + viewerKey + "Stopping a port scan needs its administrator key."), nil
			}
			_, report, err := a.stopPortScan(r)
			return report, err
		})
}

func (a *API) scanPortsForAgent(r *http.Request, in whichPorts) (any, error) {
	if !isAdmin(r) {
		return notAllowed("Not started: " + viewerKey + "Scanning ports needs its administrator key."), nil
	}
	if in.ID == 0 && in.Name != "" {
		names, err := a.labels(r)
		if err != nil {
			return nil, err
		}
		if in.ID, err = a.deviceNamed(r, in.Name, names); err != nil {
			return nil, err
		}
	}
	return a.startPortScan(r, portsWanted{in.ID, in.All, in.From, in.To})
}
