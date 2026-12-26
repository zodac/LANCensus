import { expect, test } from "vitest"
import type { Device, Mac } from "./api"
import { countDevices, hasSeveralAddresses, mainMac, menuChoices, narrow, pageOf, search, sortDevices, targetsOf, usableFilters, vendorsOf, widest, type Column, type Filters, type Labels } from "./devices"
import { ago, lasting } from "./format"

const labels = {
    deviceTypes: [{ id: 1, name: "Phone", icon: "phone", colour: "sky" }],
    owners: [{ id: 5, name: "Zoë", colour: "pink" }],
    rooms: [{ id: 7, name: "Kitchen", colour: "#1e90ff" }],
}
const anything: Filters = { tab: "all", deviceType: "", owner: "", room: "", target: "" }

function mac(address: string, ip: string, target = "eth0:10.0.0.0/8", more: Partial<Mac> = {}): Mac {
    return {
        mac: address, vendor: "", dnsName: "", status: "online", firstSeen: null, lastSeen: null, onlineSince: null,
        addresses: ip === "" ? [] : [{ target, ip, lastSeen: "2026-01-01T00:00:00Z" }], ...more,
    }
}

function device(id: number, more: Partial<Device> = {}): Device {
    return {
        id, name: "", deviceTypeId: null, ownerId: null, roomId: null, vendorName: "", notes: "", known: true, muted: false, createdAt: "", status: "online", ip: "",
        firstSeen: null, lastSeen: null, onlineSince: null, hours: [], hoursUntil: "", macs: [mac(`00:00:00:00:00:0${String(id)}`, more.ip ?? "")], ...more,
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

test("the search looks at every text, and needs every word", () => {
    const find = (query: string): number[] => ids(search(devices, query, anything, labels))
    expect(find("")).toEqual([1, 2, 3])
    expect(find("ROUTER")).toEqual([1, 2])
    expect(find("  router phone ")).toEqual([2])
    expect(find("zoë")).toEqual([2])
    expect(find("kitchen")).toEqual([1])
    expect(find("00:00:03")).toEqual([3])
    expect(find("10.0.0.1")).toEqual([1])
    expect(find("unnamed")).toEqual([3])
    expect(find("nothing")).toEqual([])
})

test("filters combine", () => {
    const find = (filters: Partial<Filters>): number[] => {
        const all = { ...anything, ...filters }
        return ids(narrow(search(devices, "", all, labels), all))
    }
    expect(find({ deviceType: "1" })).toEqual([2])
    expect(find({ deviceType: "none" })).toEqual([1, 3])
    expect(find({ deviceType: "none", tab: "offline" })).toEqual([1])
    expect(find({ owner: "5", tab: "offline" })).toEqual([])
    expect(find({ room: "7" })).toEqual([1])
    expect(find({ room: "none" })).toEqual([2, 3])
    expect(find({ tab: "new" })).toEqual([3])
    expect(find({ tab: "new", deviceType: "1" })).toEqual([])
    expect(find({ target: "eth0:10.0.0.0/8" })).toEqual([1, 2])
})

test("a menu is left out if it has only one choice, and then filters nothing", () => {
    const values = (all: Labels): string[][] => Object.values(menuChoices(devices, all)).map(menu => menu.map(({ value }) => value))
    expect(values(labels)).toEqual([["1", "none"], ["5", "none"], ["7", "none"], []])
    expect(values({ deviceTypes: [], owners: [], rooms: [] })).toEqual([[], [], [], []])
    const elsewhere = device(4, { macs: devices[0]?.macs.map(mac => ({ ...mac, addresses: mac.addresses.map(one => ({ ...one, target: "eth1:10.1.0.0/16" })) })) ?? [] })
    expect(menuChoices([...devices, elsewhere], labels).target.map(({ value }) => value)).toEqual(["eth0:10.0.0.0/8", "eth1:10.1.0.0/16"])

    const chosen: Filters = { tab: "new", deviceType: "1", owner: "none", room: "99", target: "eth0:10.0.0.0/8" }
    expect(usableFilters(chosen, menuChoices(devices, labels))).toEqual({ ...chosen, room: "", target: "" })
    expect(usableFilters(chosen, menuChoices([], { ...labels, owners: [] }))).toEqual({ ...chosen, owner: "", room: "", target: "" })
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
        return [page.number, page.count, page.first, page.devices.length, page.devices[0]?.id ?? 0]
    }
    expect(summary(1)).toEqual([1, 3, 1, 10, 1])
    expect(summary(3)).toEqual([3, 3, 21, 3, 21])
    expect(summary(9)).toEqual([3, 3, 21, 3, 21])
    expect(summary(2, many.slice(0, 10))).toEqual([1, 1, 1, 10, 1])
    expect(summary(2, [])).toEqual([1, 1, 1, 0, 0])
})

test("a few devices decide a column's width: those with its longest texts and words", () => {
    const now = new Date("2026-03-10T12:00:00Z")
    const many = Array.from({ length: 1000 }, (_, index) => device(index + 1, { name: `TV ${String(index)}` }))
    const special = [
        device(2001, { name: "A name of many short words" }), device(2002, { name: "Averyveryverylongword" }), device(2003, { vendorName: "The longest vendor of all" }),
        device(2004, { ip: "192.168.100.200" }), device(2005, { deviceTypeId: 1 }), device(2006, { ownerId: 5 }), device(2007, { roomId: 7 }),
    ]
    const found = (column: Column): number[] => ids(widest([...many, ...special], column, labels, now))
    expect(found("device")).toEqual(expect.arrayContaining([2001, 2002]))
    expect(found("device").length).toBeLessThanOrEqual(12)
    expect(found("deviceType")).toContain(2005)
    expect(found("vendor")).toContain(2003)
    expect(found("ip")).toContain(2004)
    expect(found("owner")).toContain(2006)
    expect(found("room")).toContain(2007)
    // One is enough where every text is the same
    expect(found("uptime")).toHaveLength(1)
    expect(found("status")).toHaveLength(1)
    expect(widest([], "device", labels, now)).toEqual([])
})

test("the MAC shown is the one with the IP shown", () => {
    const wifi = mac("00:00:00:00:00:0a", "10.0.0.5", undefined, { status: "offline" })
    const cable = mac("00:00:00:00:00:0b", "10.0.0.6", "eth1:10.0.0.0/8")
    const laptop = device(4, { ip: "10.0.0.6", macs: [wifi, cable] })
    expect(mainMac(laptop)).toBe(cable)
    expect(mainMac({ ...laptop, ip: "" })).toBe(wifi)
    expect(targetsOf([laptop])).toEqual(["eth0:10.0.0.0/8", "eth1:10.0.0.0/8"])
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
    expect(ids(search(both, "intel", anything, labels))).toEqual([1])
    expect(ids(search(both, "dell", anything, labels))).toEqual([2])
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
