import { expect, test } from "vitest"
import type { Device, Mac } from "./api"
import { countDevices, displayName, dnsNameOf, hasSeveralAddresses, joinPorts, linkedDnsName, mainMac, menuChoices, narrow, openPortsText, pageOf, portChangesText, randomisedText, search, searchLabels, sortDevices, targetsOf, usableFilters, vendorsOf, widest, type Column, type Filters, type Labels } from "./devices"
import { ago, lasting } from "./format"

const labels = {
    deviceTypes: [{ id: 1, name: "Phone", icon: "phone", colour: "sky" }],
    owners: [{ id: 5, name: "Zoë", colour: "pink" }],
    rooms: [{ id: 7, name: "Kitchen", colour: "#1e90ff" }],
}
const anything: Filters = { tab: "all", deviceType: [], owner: [], room: [], target: [] }

function mac(address: string, ip: string, target = "eth0:10.0.0.0/8", more: Partial<Mac> = {}): Mac {
    return {
        mac: address, randomised: false, vendor: "", dnsName: "", status: "online", firstSeen: null, lastSeen: null, onlineSince: null,
        addresses: ip === "" ? [] : [{ target, ip, lastSeen: "2026-01-01T00:00:00Z" }], ...more,
    }
}

function device(id: number, more: Partial<Device> = {}): Device {
    return {
        id, name: "", deviceTypeId: null, ownerId: null, roomId: null, vendorName: "", dnsName: "", notes: "", known: true, muted: false, inventory: "", inventoryItem: null, createdAt: "", status: "online", ip: "",
        firstSeen: null, lastSeen: null, onlineSince: null, portScan: null, hours: [], hoursUntil: "", macs: [mac(`00:00:00:00:00:0${String(id)}`, more.ip ?? "")], ...more,
    }
}

const devices = [
    device(1, { name: "Router 10", ip: "10.0.0.10", status: "offline", roomId: 7, lastSeen: "2026-01-01T00:00:00Z" }),
    device(2, { name: "router 9", ip: "10.0.0.9", deviceTypeId: 1, ownerId: 5, lastSeen: "2026-01-02T00:00:00Z" }),
    device(3, { known: false, status: "unknown" }),
]

function ids(list: Device[]): number[] {
    return list.map(one => one.id)
}

test("the search looks at the name, MACs, IPs with their DNS names, and vendor, and needs every word", () => {
    const find = (query: string): number[] => ids(search(devices, query, anything))
    expect(find("")).toEqual([1, 2, 3])
    expect(find("ROUTER")).toEqual([1, 2])
    expect(find("  router 0.9 ")).toEqual([2])
    for (const other of ["phone", "zoë", "kitchen", "offline", "new"]) {
        expect(find(other), other).toEqual([])
    }
    expect(find("00:00:03")).toEqual([3])
    expect(find("10.0.0.1")).toEqual([1])
    expect(find("unnamed")).toEqual([3])
    expect(find("nothing")).toEqual([])
    const scanned = device(4, { macs: [mac("00:00:00:00:00:04", "", "", { dnsName: "tv.lan" })] })
    const typed = { ...scanned, dnsName: "typed.lan" }
    expect([scanned, typed].map(dnsNameOf)).toEqual(["tv.lan", "typed.lan"])
    expect(["tv.lan", "typed.lan"].map(query => search([scanned, typed], query, anything))).toEqual([[scanned], [typed]])
})

test("a device is called what somebody typed, or otherwise its DNS name", () => {
    const found = device(4, { macs: [mac("00:00:00:00:00:04", "", "", { dnsName: "iPad.local" })] })
    const called = [found, { ...found, dnsName: "tablet.lan" }, { ...found, name: " " }, { ...found, name: "Zoë's iPad" }, device(5)]
    expect(called.map(displayName)).toEqual(["iPad.local", "tablet.lan", "iPad.local", "Zoë's iPad", "Unnamed device"])
    const other = device(6, { name: "Laptop" })
    const last = device(7)
    expect(ids(sortDevices([last, other, found], { column: "device", descending: false }, labels))).toEqual([4, 6, 7])
})

test("a scanned .local name is no link, but a typed one is", () => {
    const named = (dnsName: string): Device => device(4, { macs: [mac("00:00:00:00:00:04", "", "", { dnsName })] })
    const all = [named("tv.lan"), named("iPad.local"), named("iPad.LOCAL"), named("local.lan"), { ...named("iPad.local"), dnsName: "nas.local" }]
    expect(all.map(linkedDnsName)).toEqual(["tv.lan", "", "", "local.lan", "nas.local"])
    expect(search(all, "ipad.local", anything)).toHaveLength(2)
})

test("filters combine", () => {
    const find = (filters: Partial<Filters>): number[] => {
        const all = { ...anything, ...filters }
        return ids(narrow(search(devices, "", all), all))
    }
    expect(find({ deviceType: ["1"] })).toEqual([2])
    expect(find({ deviceType: ["none"] })).toEqual([1, 3])
    expect(find({ deviceType: ["none"], tab: "offline" })).toEqual([1])
    expect(find({ owner: ["5"], tab: "offline" })).toEqual([])
    expect(find({ room: ["7"] })).toEqual([1])
    expect(find({ room: ["none"] })).toEqual([2, 3])
    expect(find({ room: ["none", "7"] })).toEqual([1, 2, 3])
    expect(find({ room: ["none", "7"], owner: ["5"] })).toEqual([2])
    expect(find({ tab: "new" })).toEqual([3])
    expect(find({ tab: "new", deviceType: ["1"] })).toEqual([])
    expect(find({ target: ["eth0:10.0.0.0/8"] })).toEqual([1, 2])
})

test("labels are found by name, or by a device type's icon", () => {
    const types = [...labels.deviceTypes, { id: 2, name: "Fridge", icon: "refrigerator", colour: "sky" }]
    const find = (query: string): number[] => searchLabels(types, query).map(({ id }) => id)
    expect(find("")).toEqual([1, 2])
    expect(find(" FRID ")).toEqual([2])
    expect(find("refrig")).toEqual([2])
    expect(find("nothing")).toEqual([])
    expect(searchLabels(labels.owners, "zoë")).toEqual(labels.owners)
})

test("a menu offers what the devices have, is left out if that is only one choice, and then filters nothing", () => {
    const values = (all: Labels): string[][] => Object.values(menuChoices(devices, all)).map(menu => menu.map(({ value }) => value))
    expect(values(labels)).toEqual([["none", "1"], ["none", "5"], ["none", "7"], []])
    expect(values({ deviceTypes: [], owners: [], rooms: [] })).toEqual([[], [], [], []])
    // Labels that no device has
    expect(values({ ...labels, rooms: [...labels.rooms, { id: 8, name: "Attic", colour: "sky" }] })[2]).toEqual(["none", "7"])
    expect(Object.values(menuChoices([device(1), device(2)], labels)).flat()).toEqual([])
    const elsewhere = device(4, { macs: devices[0]?.macs.map(mac => ({ ...mac, addresses: mac.addresses.map(one => ({ ...one, target: "eth1:10.1.0.0/16" })) })) ?? [] })
    expect(menuChoices([...devices, elsewhere], labels).target.map(({ value }) => value)).toEqual(["eth0:10.0.0.0/8", "eth1:10.1.0.0/16"])

    const chosen: Filters = { tab: "new", deviceType: ["1", "98"], owner: ["none"], room: ["99"], target: ["eth0:10.0.0.0/8"] }
    expect(usableFilters(chosen, menuChoices(devices, labels))).toEqual({ ...chosen, deviceType: ["1"], room: [], target: [] })
    expect(usableFilters(chosen, menuChoices(devices, { ...labels, owners: [] }))).toEqual({ ...chosen, deviceType: ["1"], owner: [], room: [], target: [] })
})

test("an unknown device is counted, but neither as online nor offline", () => {
    expect(countDevices(devices)).toEqual({ total: 3, online: 1, offline: 1, unknown: 1, new: 1 })
})

test("sorting puts IPs in numeric order, and empty cells last both ways", () => {
    const sorted = (column: Column, descending: boolean): number[] => ids(sortDevices(devices, { column, descending }, labels))
    expect(sorted("ip", false)).toEqual([2, 1, 3])
    expect(sorted("ip", true)).toEqual([1, 2, 3])
    expect(sorted("device", false)).toEqual([2, 1, 3])
    expect(sorted("device", true)).toEqual([1, 2, 3])
    expect(sorted("lastSeen", false)).toEqual([2, 1, 3])
    expect(sorted("status", false)).toEqual([2, 3, 1])
    expect(sorted("owner", true)).toEqual([2, 1, 3])
    expect(sorted("room", true)).toEqual([1, 2, 3])
    expect(sorted("vendor", false)).toEqual([1, 2, 3])
})

test("a page has its share of the devices, and the last one stands in for those beyond it", () => {
    const many = Array.from({ length: 23 }, (_, index) => device(index + 1))
    const summary = (number: number, list = many): number[] => {
        const page = pageOf(list, number, 10)
        return [page.number, page.count, page.first, page.items.length, page.items[0]?.id ?? 0]
    }
    expect(summary(1)).toEqual([1, 3, 1, 10, 1])
    expect(summary(3)).toEqual([3, 3, 21, 3, 21])
    expect(summary(9)).toEqual([3, 3, 21, 3, 21])
    expect(summary(2, many.slice(0, 10))).toEqual([1, 1, 1, 10, 1])
    expect(summary(2, [])).toEqual([1, 1, 1, 0, 0])
})

test("a few devices decide a column's width: those with its longest texts and words", () => {
    const letters = (text: string): number => text.length
    const many = Array.from({ length: 1000 }, (_, index) => device(index + 1, { name: `TV ${String(index)}` }))
    const special = [
        device(2001, { name: "A name of many short words" }), device(2002, { name: "Averyveryverylongword" }), device(2003, { vendorName: "The longest vendor of all" }),
        device(2004, { ip: "192.168.100.200" }), device(2005, { deviceTypeId: 1 }), device(2006, { ownerId: 5 }), device(2007, { roomId: 7 }),
    ]
    const found = (column: Column): number[] => ids(widest([...many, ...special], column, labels, letters))
    expect(found("device")).toEqual(expect.arrayContaining([2001, 2002]))
    expect(found("device").length).toBeLessThanOrEqual(12)
    expect(found("deviceType")).toContain(2005)
    expect(found("vendor")).toContain(2003)
    expect(found("ip")).toContain(2004)
    expect(found("owner")).toContain(2006)
    expect(found("room")).toContain(2007)
    // An IP without a name above it is drawn larger, so a longer one below a name can be narrower
    const named = [1, 2, 3, 4].map(id => device(3000 + id, { ip: `10.213.79.20${String(id)}`, dnsName: "tv.lan" }))
    expect(ids(widest([...named, device(3005, { ip: "10.213.79.1" })], "ip", labels, letters))).toContain(3005)
    // These are as wide for every device
    expect([...found("uptime"), ...found("status"), ...found("lastSeen")]).toEqual([])
    // A wide text can have fewer letters than many others
    const wide = (text: string): number => text === "WWW" ? 100 : text.length
    expect(ids(widest([...many, ...special, device(2008, { vendorName: "WWW" })], "vendor", labels, wide))).toContain(2008)
    expect(widest([], "device", labels, letters)).toEqual([])
})

test("the MAC shown is the one with the IP shown", () => {
    const wifi = mac("00:00:00:00:00:0a", "10.0.0.5", undefined, { status: "offline" })
    const cable = mac("00:00:00:00:00:0b", "10.0.0.6", "eth1:10.0.0.0/8")
    const laptop = device(4, { ip: "10.0.0.6", macs: [wifi, cable] })
    expect(mainMac(laptop)).toBe(cable)
    expect(mainMac({ ...laptop, ip: "" })).toBe(wifi)
    expect(targetsOf([laptop])).toEqual(["eth0:10.0.0.0/8", "eth1:10.0.0.0/8"])
})

test("only a randomised MAC that is shown is explained, and only a new device should be reviewed", () => {
    const real = mac("00:00:00:00:00:0a", "10.0.0.5")
    const madeUp = mac("02:00:00:00:00:0b", "10.0.0.6", undefined, { randomised: true })
    const phone = device(4, { ip: "10.0.0.6", macs: [real, madeUp] })
    expect(randomisedText(phone, false)).toMatch(/^This device is using a randomised MAC address, .+ laptops\.$/)
    expect(randomisedText(phone, true)).toBe(`${randomisedText(phone, false)} This may be a device that is already listed, so review the list and merge the devices if needed.`)
    expect(randomisedText({ ...phone, ip: "10.0.0.5" }, true)).toBe("")
})

test("only several IPs or MACs need a list of addresses", () => {
    const one = mac("00:00:00:00:00:0a", "10.0.0.5")
    const address = (target: string, ip: string): Mac["addresses"][number] => ({ target, ip, lastSeen: "" })
    expect(hasSeveralAddresses(device(1, { macs: [one] }))).toBe(false)
    expect(hasSeveralAddresses(device(1, { macs: [mac("00:00:00:00:00:0a", "")] }))).toBe(false)
    expect(hasSeveralAddresses(device(1, { macs: [{ ...one, addresses: [address("a", "10.0.0.5"), address("b", "10.0.0.5")] }] }))).toBe(false)
    expect(hasSeveralAddresses(device(1, { macs: [{ ...one, addresses: [address("a", "10.0.0.5"), address("b", "10.1.0.5")] }] }))).toBe(true)
    expect(hasSeveralAddresses(device(1, { macs: [one, mac("00:00:00:00:00:0b", "")] }))).toBe(true)
})

test("a typed vendor is shown, found and sorted by, instead of those of the MACs", () => {
    const macs = [
        mac("00:00:00:00:00:0a", "10.0.0.5", undefined, { vendor: "Intel" }), mac("00:00:00:00:00:0b", "10.0.0.6", undefined, { vendor: "Realtek" }),
        mac("00:00:00:00:00:0c", "", undefined, { vendor: "Intel" }), mac("00:00:00:00:00:0d", ""),
    ]
    const scanned = device(1, { ip: "10.0.0.6", macs })
    const typed = device(2, { ip: "10.0.0.6", macs, vendorName: "Dell" })
    expect(vendorsOf(scanned)).toEqual(["Realtek", "Intel"])
    expect(vendorsOf(typed)).toEqual(["Dell"])
    expect(vendorsOf({ ...typed, vendorName: " " })).toEqual(["Realtek", "Intel"])
    expect(vendorsOf(device(3))).toEqual([])
    const both = [scanned, typed]
    expect(ids(search(both, "intel", anything))).toEqual([1])
    expect(ids(search(both, "dell", anything))).toEqual([2])
    expect(ids(sortDevices(both, { column: "vendor", descending: false }, labels))).toEqual([2, 1])
})

test("times are relative", () => {
    const now = new Date("2026-03-10T12:00:00Z")
    expect(ago(null, now)).toBe("Never")
    expect(ago("2026-03-10T12:00:30Z", now)).toBe("Just now")
    expect(ago("2026-03-10T11:59:01Z", now)).toBe("Just now")
    expect(ago("2026-03-10T11:58:59Z", now)).toBe("1 minute ago")
    expect(ago("2026-03-10T09:00:00Z", now)).toBe("3 hours ago")
    expect(ago("2026-03-01T09:00:00Z", now)).toBe("1 week ago")
    expect(ago("2024-01-01T00:00:00Z", now)).toBe("2 years ago")
    expect(lasting("2026-03-10T09:00:00Z", now)).toBe("3 hours")
    expect(lasting("2026-03-09T09:00:00Z", now)).toBe("1 day")
    expect(lasting("2026-03-10T11:59:30Z", now)).toBe("Less than a minute")
})

test("uptime sorts by the share of the scanned hours, and a device without any goes last", () => {
    const always = device(1, { hours: ["failed", "unknown", "online"] })
    const half = device(2, { hours: ["offline", "online"] })
    const mostly = device(5, { hours: ["partial", "online"] })
    const never = device(3, { hours: ["offline", "offline"] })
    const unknown = device(4, { hours: ["unknown", "unknown"] })
    const none = { deviceTypes: [], owners: [], rooms: [] }
    const ids = (descending: boolean): number[] => sortDevices([unknown, never, always, half, mostly], { column: "uptime", descending }, none).map(one => one.id)
    expect(ids(false)).toEqual([1, 5, 2, 3, 4])
    expect(ids(true)).toEqual([3, 2, 5, 1, 4])
})

test("open ports are sorted by how many there are, and devices never scanned come last", () => {
    const scanned = (id: number, open: number[]): Device => device(id, { portScan: { at: "2026-01-01T00:00:00Z", from: 1, to: 1024, open } })
    const all = [device(1), scanned(2, []), scanned(3, [80]), scanned(4, [22, 443])]
    expect(all.map(openPortsText)).toEqual(["", "None", "80", "22, 443"])
    const everyOther = (count: number): string => {
        const open = Array.from({ length: count }, (_, index) => 2 * index + 1)
        return openPortsText({ ...device(5), portScan: { at: "", from: 1, to: 65535, open } })
    }
    expect(everyOther(50)).toMatch(/, 97, 99$/)
    expect(everyOther(32768)).toMatch(/, 97, 99 and 32,718 more$/)
    const sorted = (descending: boolean): number[] => ids(sortDevices(all, { column: "openPorts", descending }, labels))
    expect(sorted(false)).toEqual([4, 3, 2, 1])
    expect(sorted(true)).toEqual([2, 3, 4, 1])
})

test("inventory items are sorted by name, and devices without one or its name come last", () => {
    const linked = (id: number, name: string): Device => device(id, { inventoryItem: { name, link: "" } })
    const all = [device(1), linked(2, ""), linked(3, "Switch"), linked(4, "NAS")]
    expect(ids(sortDevices(all, { column: "inventory", descending: false }, labels))).toEqual([4, 3, 1, 2])
    expect(ids(sortDevices(all, { column: "inventory", descending: true }, labels))).toEqual([3, 4, 1, 2])
})

test("three or more neighbouring ports are joined to a range", () => {
    expect(joinPorts([])).toEqual([])
    expect(joinPorts([22, 80, 81, 443])).toEqual([22, 80, 81, 443])
    expect(joinPorts([1, 2, 3, 80, 8000, 8001, 8002, 8003, 65534, 65535])).toEqual(["1–3", 80, "8000–8003", 65534, 65535])
    expect(joinPorts(Array.from({ length: 65535 }, (_, index) => index + 1))).toEqual(["1–65535"])
})

test("a port scan is only compared with the last one where both scanned", () => {
    const last = { at: "", from: 1, to: 1024, open: [22, 80, 8080] }
    const changes = (from: number, to: number, ...open: number[]): string => portChangesText(last, { from, to, open })
    expect(portChangesText(null, { from: 1, to: 1024, open: [22] })).toBe("")
    expect(changes(1, 1024, 22, 80)).toBe("")
    expect(changes(1, 1024, 22, 23, 80)).toBe("Since the last scan: 23 opened")
    expect(changes(1, 1024, 22)).toBe("Since the last scan: 80 closed")
    expect(changes(1, 1024, 23, 25, 80)).toBe("Since the last scan: 23, 25 opened; 22 closed")
    // Port 9000 wasn't scanned before, 8080 was only found by an earlier scan, and 22 isn't scanned now
    expect(changes(1, 65535, 22, 80, 9000)).toBe("")
    expect(changes(80, 443, 80, 443)).toBe("Since the last scan: 443 opened")
    expect(changes(2000, 3000, 2500)).toBe("")
})
