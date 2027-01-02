// The requests of backend/internal/web/openapi.json, and what they answer.
import { createSignal } from "solid-js"

export type Status = "online" | "offline" | "unknown"
// partial: online for a part of the hour, and offline for another. failed: its scans failed. unknown: there was none
export type Hour = Status | "partial" | "failed"

export interface Address {
    target: string
    ip: string
    lastSeen: string
}

export interface Mac {
    mac: string
    randomised: boolean // the device made it up
    vendor: string
    dnsName: string
    status: Status
    firstSeen: string | null
    lastSeen: string | null
    onlineSince: string | null
    addresses: Address[]
}

export interface PortRange {
    from: number
    to: number
}

export interface Device {
    id: number
    name: string
    deviceTypeId: number | null
    ownerId: number | null
    roomId: number | null
    vendorName: string // to show instead of the vendors of its MACs, or empty
    dnsName: string // to show instead of the DNS names of its MACs, or empty
    notes: string
    known: boolean
    muted: boolean // no notifications about it
    inventory: string // the ID of the tool with the item that it is linked to, or empty
    inventoryItem: { name: string, link: string } | null // that item, if its tool is the one that is set up. The name is empty if it was never read
    createdAt: string
    status: Status
    ip: string
    firstSeen: string | null
    lastSeen: string | null
    onlineSince: string | null
    portScan: PortRange & { at: string, open: number[] } | null // the last one, with what earlier ones found outside its range. null: there was none
    hours: Hour[] // the last 24 whole ones, the oldest first
    hoursUntil: string // when the last of them ended
    macs: Mac[]
}

export interface Period {
    status: Status
    from: string
    until: string
}

export interface Uptime {
    percentages: Array<{ days: number, percent: number | null }> // null: it wasn't scanned in that time
    timeline: Period[]
    failures: Array<{ from: string, until: string }> // of scans. The two are the same if it was only one
}

export interface DeviceType {
    id: number
    name: string
    icon: string
    colour: string
}

// An owner or a room
export interface Label {
    id: number
    name: string
    colour: string // a preset, or #rrggbb
}

export interface Target {
    target: string
    interface: string
    error: string
    failingSince: string | null
    lastSuccess: string | null
    found: number
}

export interface Me {
    signIn: boolean // people have to sign in
    oidc: boolean // with a provider
    provider: string // its name, which may be empty
    password: boolean // with a password
    user: { name: string, role: "viewer" | "admin" } | null
}

export interface AppStatus {
    version: string
    newerVersion: string // of a newer release, for administrators, or ""
    scanInterval: string // a time such as 5m, or a cron schedule
    notifications: boolean // there is an address to send them to
    inventory: { id: string, name: string } | null // the tool with items that devices can be linked to
    portScanning: boolean
    scanning: boolean
    lastScan: string | null
    targets: Target[]
}

// The last port scan, of one device or of all that were online
export interface PortScanReport extends PortRange {
    running: boolean
    stopped: boolean
    deviceId?: number // none: of all devices
    totalDevices: number
    scannedDevices: number
    skippedDevices: number // that weren't online when it started
    now?: { id: number, device: string, checkedPorts: number, ofPorts: number, openPorts: number[] } // also where it was stopped
    devices?: Array<{ id: number, openPorts: number[], saved: boolean, problem?: string }> // those that were scanned
}

export interface InventoryPhoto {
    id: string
    title: string
    thumbnail: boolean // it has one
    original: boolean // a browser can show it as it was uploaded
    primary: boolean // the one that the tool shows for the item, and the first here
}

export interface InventoryItem {
    name: string // empty: it was never read
    values: Array<{ key: string, name: string, value: string, currency: string }> // the currency's code for a price, or empty
    photos: InventoryPhoto[]
    documents: Array<{ id: string, title: string, type: string, link: string }> // none for a viewer
    link: string
    fetchedAt: string | null
    problem: string // why this is an old copy, or empty
}

export interface InventoryFound {
    id: string
    name: string
    location: string
}

export interface InventoryFields {
    available: Array<{ key: string, name: string }>
    fields: string[] // the keys of those that are shown, in their order
    problem: string // why some custom fields may be missing, or empty
}

export type NotificationEvent = "new" | "deleted" | "offline" | "returned" | "scanning" | "ip-changed"

export interface NotificationSettings {
    url: string // empty: they are off
    tag: string // empty: Apprise's services without a tag
    events: NotificationEvent[]
    offlineHours: number
}

// The login ended while the app was open. Any refused request notices it, and the next refresh that works clears it, such as
// after logging in again in another tab.
export const [signedOut, setSignedOut] = createSignal(false)

export class SignedOutError extends Error {
    constructor() {
        super("You are logged out")
    }
}

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE"

async function send(method: Method, path: string, body?: object): Promise<Response> {
    let response: Response
    try {
        response = await fetch(path, {
            method,
            headers: body ? { "Content-Type": "application/json" } : {},
            body: body ? JSON.stringify(body) : undefined,
        })
    } catch (error) {
        throw new Error("LANCensus can't be reached", { cause: error })
    }
    if (response.status === 401) {
        setSignedOut(true)
        throw new SignedOutError()
    }
    if (!response.ok) {
        throw new Error(await problemIn(response))
    }
    return response
}

// What the server says is wrong, as it writes that in lower case.
export function sentence(problem: string): string {
    return problem.charAt(0).toUpperCase() + problem.slice(1)
}

// The app explains its errors. A reverse proxy in front of it may answer with something else.
async function problemIn(response: Response): Promise<string> {
    try {
        const { error } = await response.json() as { error?: unknown }
        if (typeof error === "string" && error !== "") {
            return sentence(error)
        }
    } catch {
        // Not JSON
    }
    return `The server answered ${String(response.status)} ${response.statusText}`.trimEnd()
}

// Where the API has a device.
export function deviceApi(id: number): string {
    return `/api/devices/${String(id)}`
}

export async function get<T>(path: string): Promise<T> {
    return await (await send("GET", path)).json() as T
}

export async function post<T>(path: string, body: object): Promise<T> {
    return await (await send("POST", path, body)).json() as T
}

export async function put<T>(path: string, body: object): Promise<T> {
    return await (await send("PUT", path, body)).json() as T
}

// The fields that somebody changed, to send only those: an edit without any needs no request, and never undoes what was changed elsewhere meanwhile.
export function changedFields<T extends object>(before: T, now: T): Partial<T> {
    return Object.fromEntries(Object.entries(now).filter(([field, value]) => before[field as keyof T] !== value)) as Partial<T>
}

export async function patch<T>(path: string, body: object): Promise<T> {
    return await (await send("PATCH", path, body)).json() as T
}

// For requests whose answer is empty, or isn't needed.
export async function change(method: Method, path: string, body?: object): Promise<void> {
    await send(method, path, body)
}
