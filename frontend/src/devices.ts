// Searching, filtering, sorting and counting the list of devices. Nothing here touches the page.
import type { Category, Device, Label, Mac, Status } from "./api"

export type Tab = "all" | "online" | "offline" | "new"
export type Column = "device" | "owner" | "room" | "ip" | "vendor" | "status" | "uptime" | "lastSeen"

// The category, owner and room are IDs as text: "" is any, and "none" those without one.
export interface Filters {
    tab: Tab
    category: string
    owner: string
    room: string
    target: string
}

export interface Sort {
    column: Column
    descending: boolean
}

export interface Labels {
    categories: Category[]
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

export function displayName(device: Device): string {
    return device.name.trim() === "" ? "Unnamed device" : device.name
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

export function categoryOf(device: Device, categories: Category[]): Category | undefined {
    return categories.find(category => category.id === device.categoryId)
}

export function ownerOf(device: Device, owners: Label[]): Label | undefined {
    return owners.find(owner => owner.id === device.ownerId)
}

export function roomOf(device: Device, rooms: Label[]): Label | undefined {
    return rooms.find(room => room.id === device.roomId)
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
        categoryOf(device, labels.categories)?.name ?? "",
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
        matchesLabel(device.categoryId, filters.category)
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
    const scanned = device.hours.filter(hour => hour !== "unknown")
    return scanned.length === 0 ? undefined : scanned.reduce((total, hour) => total + (hour === "online" ? 1 : hour === "partial" ? 0.5 : 0), 0) / scanned.length
}

// The values to sort by. Undefined is an empty cell, which goes last in either direction.
const sortValues: Record<Column, (device: Device, labels: Labels) => string | number | undefined> = {
    device: device => filled(device.name),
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
