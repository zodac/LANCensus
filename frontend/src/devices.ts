// Searching, filtering, sorting and counting the list of devices. Nothing here touches the page.
import type { Device, DeviceType, Label, Mac, PortRange, Status } from "./api"
import { macText } from "./format"

export type Tab = "all" | "online" | "offline" | "new"
export type Column = "device" | "deviceType" | "owner" | "room" | "ip" | "vendor" | "openPorts" | "inventory" | "status" | "uptime" | "lastSeen"

// A device needs one of the values in each menu, of which an empty one filters nothing. The device type, owner and room are IDs as text, and "none"
// is for those without one.
export interface Filters {
    tab: Tab
    deviceType: string[]
    owner: string[]
    room: string[]
    target: string[]
}

export interface Option {
    value: string
    label: string
    look?: { name: string, colour: string, icon?: string } // of a label
}

export interface Sort {
    column: Column
    descending: boolean
}

export interface Labels {
    deviceTypes: DeviceType[]
    owners: Label[]
    rooms: Label[]
}

export interface Counts {
    total: number
    online: number
    offline: number
    unknown: number
    new: number
}

// Options for device types, owners or rooms, whose IDs are numbers.
export function labelOptions(labels: Label[]): Option[] {
    return labels.map(label => ({ value: String(label.id), label: label.name, look: label }))
}

export const UNNAMED = "Unnamed device"

// The name that somebody typed, or otherwise the DNS name, which a scan can find.
export function displayName(device: Device): string {
    return filled(device.name) ?? unnamedText(device)
}

// What to call a device as long as nobody names it.
export function unnamedText(device: Device): string {
    return dnsNameOf(device) || UNNAMED
}

// The MAC to show where there is room for one: the one that has the IP address shown.
export function mainMac(device: Device): Mac | undefined {
    const holders = device.macs.filter(mac => mac.addresses.some(address => address.ip === device.ip))
    return holders.find(mac => mac.status === "online") ?? holders[0] ?? device.macs[0]
}

// The DNS name that somebody typed, or otherwise the one of the address shown, or "".
export function dnsNameOf(device: Device): string {
    return filled(device.dnsName) ?? scannedDnsName(device)
}

export function scannedDnsName(device: Device): string {
    return mainMac(device)?.dnsName ?? ""
}

// The DNS name to link to, or "". A scanned one that ends in .local comes from the device itself by mDNS. The network's DNS doesn't know it, so
// it would only open on some computers.
export function linkedDnsName(device: Device): string {
    const scanned = scannedDnsName(device)
    return filled(device.dnsName) ?? (/\.local\.?$/i.test(scanned) ? "" : scanned)
}

// Whether its addresses need a list. Several MACs always do, even with one IP, as only the list can split them again.
export function hasSeveralAddresses(device: Device): boolean {
    return device.macs.length > 1 || new Set(device.macs.flatMap(mac => mac.addresses.map(address => address.ip))).size > 1
}

// The vendors to show: the one that somebody typed, or otherwise those of its MACs, with the one of the MAC shown first.
export function vendorsOf(device: Device): string[] {
    const typed = filled(device.vendorName)
    return typed === undefined ? scannedVendors(device) : [typed]
}

// About the MAC shown, if the device made it up, or "". review: also what to do about it, for who can do that and hasn't yet.
export function randomisedText(device: Device, review: boolean): string {
    if (mainMac(device)?.randomised !== true) {
        return ""
    }
    const what = "This device is using a randomised MAC address, which is a common privacy feature for some devices, like smartphones and laptops."
    return review ? `${what} This may be a device that is already listed, so review the list and merge the devices if needed.` : what
}

export function scannedVendors(device: Device): string[] {
    const found = [mainMac(device), ...device.macs].map(mac => filled(mac?.vendor)).filter(vendor => vendor !== undefined)
    return [...new Set(found)]
}

export const MANY_PORTS = 50 // or ranges. More than these don't fit in a tooltip, and scroll on the device's page
const LEAST_IN_RANGE = 3 // two neighbours are no longer as single ports, which have links

// Sorted ports, with neighbours joined to a range such as "8000–8059".
export function joinPorts(ports: number[]): Array<number | string> {
    const joined: Array<number | string> = []
    for (let start = 0, end = 0; start < ports.length; start = end) {
        const first = ports[start] ?? 0
        do {
            end++
        } while (ports[end] === first + end - start)
        if (end - start < LEAST_IN_RANGE) {
            joined.push(...ports.slice(start, end))
        } else {
            joined.push(`${String(first)}–${String(ports[end - 1])}`)
        }
    }
    return joined
}

// Sorted ports as text, with only the first ones if there are very many.
function portsText(ports: number[]): string {
    const joined = joinPorts(ports)
    const more = joined.length > MANY_PORTS ? ` and ${(joined.length - MANY_PORTS).toLocaleString("en")} more` : ""
    return joined.slice(0, MANY_PORTS).join(", ") + more
}

// "" if they were never scanned.
export function openPortsText(device: Device): string {
    return device.portScan === null ? "" : portsText(device.portScan.open) || "None"
}

// What a scan found that the last one didn't, or the other way round. Only of the ports that both scanned, as nothing is known about the others.
// "" if nothing changed, or there was no scan before.
export function portChangesText(last: Device["portScan"], scan: PortRange & { open: number[] }): string {
    if (last === null) {
        return ""
    }
    const [from, to] = [Math.max(last.from, scan.from), Math.min(last.to, scan.to)]
    const missing = (ports: number[], others: number[]): string => {
        const known = new Set(others)
        return portsText(ports.filter(port => port >= from && port <= to && !known.has(port)))
    }
    const [opened, closed] = [missing(scan.open, last.open), missing(last.open, scan.open)]
    const changes = [opened && `${opened} opened`, closed && `${closed} closed`].filter(change => change !== "")
    return changes.length === 0 ? "" : `Since the last scan: ${changes.join("; ")}`
}

export function deviceTypeOf(device: Device, deviceTypes: DeviceType[]): DeviceType | undefined {
    return deviceTypes.find(deviceType => deviceType.id === device.deviceTypeId)
}

export function ownerOf(device: Device, owners: Label[]): Label | undefined {
    return owners.find(owner => owner.id === device.ownerId)
}

export function roomOf(device: Device, rooms: Label[]): Label | undefined {
    return rooms.find(room => room.id === device.roomId)
}

export type Menu = "deviceType" | "owner" | "room" | "target"

// What each menu can filter by, beside everything: only what some device has. One with a single choice is empty, and isn't shown, as it would change
// nothing.
export function menuChoices(devices: Device[], labels: Labels): Record<Menu, Option[]> {
    const several = (options: Option[]): Option[] => options.length > 1 ? options : []
    const orNone = (list: Label[], none: string, idOf: (device: Device) => number | null): Option[] => {
        const used = new Set(devices.map(device => String(idOf(device) ?? "none")))
        return several([{ value: "none", label: none }, ...labelOptions(list)].filter(({ value }) => used.has(value)))
    }
    return {
        deviceType: orNone(labels.deviceTypes, "No device type", device => device.deviceTypeId),
        owner: orNone(labels.owners, "No owner", device => device.ownerId),
        room: orNone(labels.rooms, "No room", device => device.roomId),
        target: several(targetsOf(devices).map(target => ({ value: target, label: target }))),
    }
}

// The filters without those that no menu offers now: one for something that has been deleted since would hide every device.
export function usableFilters(filters: Filters, choices: Record<Menu, Option[]>): Filters {
    const usable = (menu: Menu): string[] => filters[menu].filter(value => choices[menu].some(choice => choice.value === value))
    return { ...filters, deviceType: usable("deviceType"), owner: usable("owner"), room: usable("room"), target: usable("target") }
}

export function targetsOf(devices: Device[]): string[] {
    const targets = devices.flatMap(device => device.macs.flatMap(mac => mac.addresses.map(address => address.target)))
    return [...new Set(targets)].sort()
}

function matchesLabel(id: number | null, wanted: string[]): boolean {
    return wanted.length === 0 || wanted.includes(id === null ? "none" : String(id))
}

function matchesSearch(device: Device, words: string[]): boolean {
    if (words.length === 0) {
        return true
    }
    const text = [
        displayName(device),
        device.ip,
        dnsNameOf(device),
        ...vendorsOf(device),
        ...device.macs.flatMap(mac => [mac.mac, device.dnsName === "" ? mac.dnsName : "", ...mac.addresses.map(address => address.ip)]),
    ].join("\n").toLowerCase()
    return words.every(word => text.includes(word))
}

// What the search and the menus leave. The tiles count these.
export function search(devices: Device[], query: string, filters: Filters): Device[] {
    const words = query.toLowerCase().split(/\s+/).filter(word => word !== "")
    return devices.filter(device =>
        matchesLabel(device.deviceTypeId, filters.deviceType)
        && matchesLabel(device.ownerId, filters.owner)
        && matchesLabel(device.roomId, filters.room)
        && (filters.target.length === 0 || targetsOf([device]).some(target => filters.target.includes(target)))
        && matchesSearch(device, words))
}

// By name, or by the name of a device type's icon.
export function searchLabels<T extends Label | DeviceType>(labels: T[], query: string): T[] {
    const wanted = query.trim().toLowerCase()
    return labels.filter(label => [label.name, "icon" in label ? label.icon : ""].some(text => text.toLowerCase().includes(wanted)))
}

// What the chosen tab leaves of those.
export function narrow(devices: Device[], filters: Filters): Device[] {
    return devices.filter(device => filters.tab === "all" || (filters.tab === "new" ? !device.known : device.status === filters.tab))
}

export function countDevices(devices: Device[]): Counts {
    const having = (status: Status): number => devices.filter(device => device.status === status).length
    return {
        total: devices.length,
        online: having("online"),
        offline: having("offline"),
        unknown: having("unknown"),
        new: devices.filter(device => !device.known).length,
    }
}

export const pageSizes = [10, 25, 50, 100]
export const usualPageSize = 25

export interface Page<T> {
    items: T[]
    number: number // from 1
    count: number
    first: number // the place of its first item among all of them, from 1
}

// So that several MACs take no more room than one: the one shown for the device, and how many more it has.
export function shortMacs(device: Device): string {
    return macText(mainMac(device)?.mac) + (device.macs.length > 1 ? ` +${String(device.macs.length - 1)}` : "")
}

// One page of a list. There can be fewer pages than there were, and then it is the last one.
export function pageOf<T>(all: T[], number: number, size: number): Page<T> {
    const count = Math.max(1, Math.ceil(all.length / size))
    const usable = Math.min(Math.max(1, number), count)
    const start = (usable - 1) * size
    return { items: all.slice(start, start + size), number: usable, count, first: start + 1 }
}

const WIDEST = 3 // texts by each measure, as a badge or another font can make the next one wider

// The texts in each column, one for each part that stays on a line of its own. The other columns are as wide for every device.
const columnTexts: Partial<Record<Column, (device: Device, labels: Labels) => string[]>> = {
    device: device => {
        const icon = mainMac(device)?.randomised === true ? "   " : "" // as wide
        return [displayName(device) + (device.known ? "" : " New"), shortMacs(device) + icon]
    },
    deviceType: (device, labels) => [nameOf(deviceTypeOf(device, labels.deviceTypes))],
    owner: (device, labels) => [nameOf(ownerOf(device, labels.owners))],
    room: (device, labels) => [nameOf(roomOf(device, labels.rooms))],
    ip: device => {
        const name = linkedDnsName(device)
        return name === "" ? ["", "", device.ip] : [name, device.ip, ""] // an IP is smaller below a name than alone
    },
    vendor: device => [vendorsOf(device)[0] ?? ""],
    openPorts: device => [openPortsText(device)],
    inventory: device => [device.inventoryItem?.name ?? ""],
}

function nameOf(label: Label | undefined): string {
    return label?.name ?? ""
}

// The few devices that decide how wide a column is, so that not all of them have to be drawn for that. It is at least as wide as its longest
// word, and at best as its longest text. widthOf: in the font that draws it, as the text with the most letters isn't always the widest.
export function widest(devices: Device[], column: Column, labels: Labels, widthOf: (text: string) => number): Device[] {
    const longestWord = (text: string): number => Math.max(...text.split(/\s+/).map(widthOf))
    const parts: Array<Map<string, Device>> = [] // for each, a device with each different text
    for (const device of devices) {
        columnTexts[column]?.(device, labels).forEach((text, part) => {
            (parts[part] ??= new Map<string, Device>()).set(text, device)
        })
    }
    const found = new Set<Device>()
    for (const texts of parts) {
        for (const measure of [widthOf, longestWord]) {
            const longest = [...texts].map(([text, device]) => ({ device, length: measure(text) })).sort((a, b) => b.length - a.length)
            longest.slice(0, WIDEST).forEach(({ device }) => found.add(device))
        }
    }
    return [...found]
}

const words = new Intl.Collator("en", { sensitivity: "base", numeric: true })

function ipNumber(ip: string): number {
    return ip.split(".").reduce((total, part) => total * 256 + Number(part), 0)
}

const statusOrder: Record<Status, number> = { online: 0, unknown: 1, offline: 2 }

function filled(text = ""): string | undefined {
    return text.trim() === "" ? undefined : text
}

// The share of the scanned hours of the last day in which it was online. Partly online is half an hour.
function hoursOnline(device: Device): number | undefined {
    const scanned = device.hours.filter(hour => hour !== "unknown" && hour !== "failed")
    return scanned.length === 0 ? undefined : scanned.reduce((total, hour) => total + (hour === "online" ? 1 : hour === "partial" ? 0.5 : 0), 0) / scanned.length
}

// The values to sort by. Undefined is an empty cell, which goes last in either direction.
const sortValues: Record<Column, (device: Device, labels: Labels) => string | number | undefined> = {
    device: device => filled(device.name) ?? filled(dnsNameOf(device)),
    deviceType: (device, labels) => deviceTypeOf(device, labels.deviceTypes)?.name,
    owner: (device, labels) => ownerOf(device, labels.owners)?.name,
    room: (device, labels) => roomOf(device, labels.rooms)?.name,
    ip: device => device.ip === "" ? undefined : ipNumber(device.ip),
    vendor: device => vendorsOf(device)[0],
    inventory: device => filled(device.inventoryItem?.name),
    status: device => statusOrder[device.status],
    // Negative, so that the first click puts the most and the latest at the top
    openPorts: device => device.portScan === null ? undefined : -device.portScan.open.length,
    uptime: device => {
        const share = hoursOnline(device)
        return share === undefined ? undefined : -share
    },
    lastSeen: device => device.lastSeen === null ? undefined : -new Date(device.lastSeen).getTime(),
}

function compare(a: string | number, b: string | number): number {
    return typeof a === "number" && typeof b === "number" ? a - b : words.compare(String(a), String(b))
}

export function sortDevices(devices: Device[], sort: Sort, labels: Labels): Device[] {
    const direction = sort.descending ? -1 : 1
    return devices
        .map(device => ({ device, value: sortValues[sort.column](device, labels) }))
        .sort((a, b) => {
            if (a.value === undefined || b.value === undefined) {
                return Number(a.value === undefined) - Number(b.value === undefined) || a.device.id - b.device.id
            }
            return compare(a.value, b.value) * direction || a.device.id - b.device.id
        })
        .map(({ device }) => device)
}
