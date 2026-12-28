// The order of the device list's columns, and which of them are shown.
import type { Device } from "./api"
import type { Column } from "./devices"

export interface ColumnChoice {
    column: Column
    shown: boolean
    width?: number // in pixels, if somebody chose one
    evenEmpty?: boolean // somebody ticked it, so it is also shown if no device has anything in it
}

export const usualColumns: ColumnChoice[] = (["device", "deviceType", "owner", "room", "ip", "vendor", "openPorts", "inventory", "status", "lastSeen", "uptime"] as const)
    .map(column => ({ column, shown: true }))

// It has the device's name and the link to its page
export const alwaysShown: Column = "device"

const NARROWEST = 60
const WIDEST = 1000
export const RESIZE_STEP = 16

// What a cell can't be narrower than, without covering the next one
const leastWidths: Partial<Record<Column, number>> = { device: 160, ip: 80, status: 104, lastSeen: 90, uptime: 110 }

// Gives a column a width, or without one the usual again. least: what its header needs.
export function resize(columns: ColumnChoice[], column: Column, width: number | undefined, least = NARROWEST): ColumnChoice[] {
    return columns.map(one => {
        if (one.column !== column) {
            return one
        }
        const { width: _, ...rest } = one
        return width === undefined ? rest : { ...rest, width: Math.round(Math.min(Math.max(width, least, leastWidths[column] ?? NARROWEST), WIDEST)) }
    })
}

function usableWidth(width: unknown): { width?: number } {
    return typeof width === "number" && width >= NARROWEST && width <= WIDEST ? { width } : {}
}

// Makes a usable list of what the browser remembered, which can be nonsense, or from before a column existed.
// Such a column goes after the one that it usually follows.
export function arrange(saved: unknown): ColumnChoice[] {
    const found = new Map<Column, ColumnChoice>()
    for (const one of Array.isArray(saved) ? saved as Array<Partial<ColumnChoice> | null> : []) {
        const known = usualColumns.find(({ column }) => column === one?.column)
        if (known) {
            found.set(known.column, {
                column: known.column, shown: one?.shown !== false || known.column === alwaysShown, ...one?.evenEmpty === true ? { evenEmpty: true } : {}, ...usableWidth(one?.width),
            })
        }
    }
    const arranged = [...found.values()]
    usualColumns.forEach((usual, index) => {
        if (!found.has(usual.column)) {
            const previous = usualColumns[index - 1]?.column
            arranged.splice(arranged.findIndex(({ column }) => column === previous) + 1, 0, usual)
        }
    })
    return arranged
}

type Contents = Pick<Device, "deviceTypeId" | "ownerId" | "roomId" | "portScan" | "inventoryItem">

const hasContent: Partial<Record<Column, (device: Contents) => boolean>> = {
    deviceType: device => device.deviceTypeId !== null,
    owner: device => device.ownerId !== null,
    room: device => device.roomId !== null,
    openPorts: device => device.portScan !== null && device.portScan.open.length > 0,
    inventory: device => device.inventoryItem !== null,
}

// The columns to draw. The device type, owner, room, open ports and inventory are left out while no device at all has one, unless somebody ticked them. That
// needs every device, and not only those that the filters show, which should change no columns.
export function drawnColumns(columns: ColumnChoice[], devices: Contents[]): Column[] {
    const isEmpty = (column: Column): boolean => {
        const has = hasContent[column]
        return has !== undefined && !devices.some(has)
    }
    return columns.filter(one => one.shown && (one.evenEmpty === true || !isEmpty(one.column))).map(one => one.column)
}

// The widths, for the style sheet's grid. Each column is as wide as its longest text if there is room, and the uptime gets all that is left. The vendor,
// the open ports and the inventory can be cut short. One that somebody resized keeps that width. The first and last are the box to tick and the menu.
const canBeCut: Column[] = ["vendor", "openPorts", "inventory"]

export function tracks(shown: Column[], columns: ColumnChoice[] = []): string {
    const chosen = (column: Column): number | undefined => columns.find(one => one.column === column)?.width
    const widths = shown.map(column => {
        const width = chosen(column)
        if (width !== undefined) {
            return `${String(width)}px`
        }
        const least = canBeCut.includes(column) ? "var(--vendor)" : "min-content"
        return `minmax(${least}, ${column === "uptime" ? "1fr" : "max-content"})`
    })
    return ["44px", ...widths, shown.includes("uptime") && chosen("uptime") === undefined ? "44px" : "minmax(44px, 1fr)"].join(" ")
}

// Puts a column before another one, or at the end.
export function move(columns: ColumnChoice[], column: Column, before: Column | undefined): ColumnChoice[] {
    const moved = columns.find(one => one.column === column)
    if (!moved || column === before) {
        return columns
    }
    const rest = columns.filter(one => one !== moved)
    const index = rest.findIndex(one => one.column === before)
    return index < 0 ? [...rest, moved] : rest.toSpliced(index, 0, moved)
}
