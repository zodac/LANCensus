// Searching, filtering, sorting and counting the list of devices. Nothing here touches the page.
import type { Device, DeviceType, Label, Mac, Status } from "./api"
import { ago, macText } from "./format"

export type Tab = "all" | "online" | "offline" | "new"
export type Column = "device" | "deviceType" | "owner" | "room" | "ip" | "vendor" | "status" | "uptime" | "lastSeen"

// The device type, owner and room are IDs as text: "" is any, and "none" those without one.
export interface Filters {
    tab: Tab
    deviceType: string
    owner: string
    room: string
    target: string
}

export interface Option {
    value: string
    label: string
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
    return labels.map(({ id, name }) => ({ value: String(id), label: name }))
}

export const UNNAMED = "Unnamed device"

export function displayName(device: Device): string {
    return device.name.trim() === "" ? UNNAMED : device.name
}

// The MAC to show where there is room for one: the one that has the IP address shown.
export function mainMac(device: Device): Mac | undefined {
    const holders = device.macs.filter(mac => mac.addresses.some(address => address.ip === device.ip))
    return holders.find(mac => mac.status === "online") ?? holders[0] ?? device.macs[0]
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

export function scannedVendors(device: Device): string[] {
    const found = [mainMac(device), ...device.macs].map(mac => filled(mac?.vendor)).filter(vendor => vendor !== undefined)
    return [...new Set(found)]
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

// What each menu can filter by, beside everything. One with a single choice is empty, and isn't shown, as it would change nothing worth asking.
export function menuChoices(devices: Device[], labels: Labels): Record<Menu, Option[]> {
    const several = (options: Option[]): Option[] => options.length > 1 ? options : []
    const orNone = (list: Label[], none: string): Option[] => several([...labelOptions(list), { value: "none", label: none }])
    return {
        deviceType: orNone(labels.deviceTypes, "No device type"),
        owner: orNone(labels.owners, "No owner"),
        room: orNone(labels.rooms, "No room"),
        target: several(targetsOf(devices).map(target => ({ value: target, label: target }))),
    }
}

// The filters without those that no menu offers now: one for something that has been deleted since would hide every device.
export function usableFilters(filters: Filters, choices: Record<Menu, Option[]>): Filters {
    const usable = (menu: Menu): string => choices[menu].some(choice => choice.value === filters[menu]) ? filters[menu] : ""
    return { ...filters, deviceType: usable("deviceType"), owner: usable("owner"), room: usable("room"), target: usable("target") }
}

export function targetsOf(devices: Device[]): string[] {
    const targets = devices.flatMap(device => device.macs.flatMap(mac => mac.addresses.map(address => address.target)))
    return [...new Set(targets)].sort()
}

function matchesLabel(id: number | null, wanted: string): boolean {
    return wanted === "" || (id === null ? "none" : String(id)) === wanted
}

function matchesSearch(device: Device, words: string[], labels: Labels): boolean {
    if (words.length === 0) {
        return true
    }
    const text = [
        displayName(device),
        device.status,
        device.known ? "" : "new",
        device.ip,
        deviceTypeOf(device, labels.deviceTypes)?.name ?? "",
        ownerOf(device, labels.owners)?.name ?? "",
        roomOf(device, labels.rooms)?.name ?? "",
        ...vendorsOf(device),
        ...device.macs.flatMap(mac => [mac.mac, mac.dnsName, ...mac.addresses.map(address => address.ip)]),
    ].join("\n").toLowerCase()
    return words.every(word => text.includes(word))
}

// What the search and the menus leave. The tiles count these.
export function search(devices: Device[], query: string, filters: Filters, labels: Labels): Device[] {
    const words = query.toLowerCase().split(/\s+/).filter(word => word !== "")
    return devices.filter(device =>
        matchesLabel(device.deviceTypeId, filters.deviceType)
        && matchesLabel(device.ownerId, filters.owner)
        && matchesLabel(device.roomId, filters.room)
        && (filters.target === "" || targetsOf([device]).includes(filters.target))
        && matchesSearch(device, words, labels))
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

export interface Page {
    devices: Device[]
    number: number // from 1
    count: number
    first: number // the place of its first device among all of them, from 1
}

// One page of the devices. There can be fewer pages than there were, and then it is the last one.
export function pageOf(devices: Device[], number: number, size: number): Page {
    const count = Math.max(1, Math.ceil(devices.length / size))
    const usable = Math.min(Math.max(1, number), count)
    const start = (usable - 1) * size
    return { devices: devices.slice(start, start + size), number: usable, count, first: start + 1 }
}

const WIDEST = 3 // texts by each measure, as the longest isn't always the widest

// The texts in each column, one for each part that stays on a line of its own. The hours are as wide for every device.
const columnTexts: Record<Column, (device: Device, labels: Labels, now: Date) => string[]> = {
    device: device => {
        const more = device.macs.length > 1 ? ` +${String(device.macs.length - 1)}` : ""
        return [displayName(device) + (device.known ? "" : " New"), `${macText(mainMac(device)?.mac)}${more}`]
    },
    deviceType: (device, labels) => [nameOf(deviceTypeOf(device, labels.deviceTypes))],
    owner: (device, labels) => [nameOf(ownerOf(device, labels.owners))],
    room: (device, labels) => [nameOf(roomOf(device, labels.rooms))],
    ip: device => [device.ip],
    vendor: device => [vendorsOf(device)[0] ?? ""],
    status: device => [device.status],
    uptime: () => [""],
    lastSeen: (device, _, now) => [ago(device.lastSeen, now)],
}

function nameOf(label: Label | undefined): string {
    return label?.name ?? ""
}

function longestWord(text: string): number {
    return Math.max(...text.split(/\s+/).map(word => word.length))
}

// The few devices that decide how wide a column is, so that not all of them have to be drawn for that. It is at least as wide as its longest
// word, and at best as its longest text.
export function widest(devices: Device[], column: Column, labels: Labels, now: Date): Device[] {
    const parts: Array<Map<string, Device>> = [] // for each, a device with each different text
    for (const device of devices) {
        columnTexts[column](device, labels, now).forEach((text, part) => {
            (parts[part] ??= new Map<string, Device>()).set(text, device)
        })
    }
    const found = new Set<Device>()
    for (const texts of parts) {
        for (const measure of [(text: string): number => text.length, longestWord]) {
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
    device: device => filled(device.name),
    deviceType: (device, labels) => deviceTypeOf(device, labels.deviceTypes)?.name,
    owner: (device, labels) => ownerOf(device, labels.owners)?.name,
    room: (device, labels) => roomOf(device, labels.rooms)?.name,
    ip: device => device.ip === "" ? undefined : ipNumber(device.ip),
    vendor: device => vendorsOf(device)[0],
    status: device => statusOrder[device.status],
    // Negative, so that the first click puts the most and the latest at the top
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
