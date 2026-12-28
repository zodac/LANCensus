import { expect, test } from "vitest"
import type { Device } from "./api"
import { arrange, drawnColumns, move, resize, tracks, usualColumns, type ColumnChoice } from "./columns"

const names = (columns: ColumnChoice[]): string => columns.map(({ column, shown }) => shown ? column : `(${column})`).join(" ")

test("a column moves before another, or to the end", () => {
    expect(names(move(usualColumns, "status", "owner"))).toBe("device deviceType status owner room ip vendor openPorts inventory lastSeen uptime")
    expect(names(move(usualColumns, "device", "ip"))).toBe("deviceType owner room device ip vendor openPorts inventory status lastSeen uptime")
    expect(names(move(usualColumns, "owner", undefined))).toBe("device deviceType room ip vendor openPorts inventory status lastSeen uptime owner")
    expect(move(usualColumns, "owner", "owner")).toBe(usualColumns)
})

test("remembered columns are repaired", () => {
    expect(arrange(undefined)).toEqual(usualColumns)
    expect(arrange("nonsense")).toEqual(usualColumns)
    const saved = [{ column: "ip", shown: false }, null, { column: "gone", shown: true }, { column: "device", shown: false }, { column: "ip", shown: false }]
    expect(names(arrange(saved))).toBe("(ip) vendor openPorts inventory status lastSeen uptime device deviceType owner room")
    // From before the device type had a column
    expect(arrange(usualColumns.filter(({ column }) => column !== "deviceType"))).toEqual(usualColumns)
})

test("the uptime gets the space that is left, or the menu at the end without it", () => {
    expect(tracks(["device", "uptime", "vendor"])).toBe("44px minmax(min-content, max-content) minmax(min-content, 1fr) minmax(var(--vendor), max-content) 44px")
    expect(tracks(["openPorts"])).toBe("44px minmax(var(--vendor), max-content) minmax(44px, 1fr)")
    expect(tracks(["device"])).toBe("44px minmax(min-content, max-content) minmax(44px, 1fr)")
})

test("a column of labels, open ports or inventory items is left out while no device has one, unless it was ticked", () => {
    type Ids = Pick<Device, "deviceTypeId" | "ownerId" | "roomId" | "portScan" | "inventoryItem">
    const device = (ids: Partial<Ids>): Ids => ({ deviceTypeId: null, ownerId: null, roomId: null, portScan: null, inventoryItem: null, ...ids })
    const drawn = (columns: ColumnChoice[], ...devices: Ids[]): string => drawnColumns(columns, devices).join(" ")
    expect(drawn(usualColumns, device({}), device({}))).toBe("device ip vendor status lastSeen uptime")
    expect(drawn(usualColumns, device({}), device({ roomId: 3 }))).toBe("device room ip vendor status lastSeen uptime")
    const ticked = arrange([{ column: "owner", shown: true, evenEmpty: true }, { column: "room", shown: false }])
    expect(drawn(ticked, device({ roomId: 3 }))).toBe("device owner ip vendor status lastSeen uptime")
    // Open ports are the same, and a scan that found none isn't enough
    const scanned = (...open: number[]): Ids => device({ portScan: { at: "", from: 1, to: 65535, open } })
    expect(drawn(usualColumns, device({}), scanned())).toBe("device ip vendor status lastSeen uptime")
    expect(drawn(usualColumns, scanned(), scanned(22))).toBe("device ip vendor openPorts status lastSeen uptime")
    expect(drawn(arrange([{ column: "openPorts", shown: false }]), scanned(22))).toBe("device ip vendor status lastSeen uptime")
    expect(drawn(arrange([{ column: "openPorts", shown: true, evenEmpty: true }]), device({}))).toBe("device ip vendor openPorts status lastSeen uptime")
    // And so is the inventory
    expect(drawn(usualColumns, device({}), device({ inventoryItem: { name: "", link: "" } }))).toBe("device ip vendor inventory status lastSeen uptime")
})

test("a resized column keeps its width, within limits, until it is reset", () => {
    const wide = resize(usualColumns, "vendor", 300.4)
    expect(tracks(["vendor", "uptime"], wide)).toBe("44px 300px minmax(min-content, 1fr) 44px")
    expect(tracks(["uptime"], resize(usualColumns, "uptime", 200))).toBe("44px 200px minmax(44px, 1fr)")
    expect(arrange(JSON.parse(JSON.stringify(wide)))).toEqual(wide)
    expect(resize(wide, "vendor", undefined)).toEqual(usualColumns)
    const width = (columns: ColumnChoice[]): number | undefined => columns.find(({ column }) => column === "vendor")?.width
    expect([1, 5000].map(chosen => width(resize(wide, "vendor", chosen)))).toEqual([60, 1000])
    expect(width(resize(wide, "vendor", 1, 90))).toBe(90) // what its header needs
    expect(arrange([{ column: "vendor", shown: true, width: "wide" }])).toEqual(arrange([{ column: "vendor", shown: true }]))
})
