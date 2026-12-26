// The order of the device list's columns, and which of them are shown.
import type { Column } from "./devices"

export interface ColumnChoice {
    column: Column
    shown: boolean
}

export const usualColumns: ColumnChoice[] = (["device", "deviceType", "owner", "room", "ip", "vendor", "status", "uptime", "lastSeen"] as const).map(column => ({ column, shown: true }))

// It has the device's name and the link to its page
export const alwaysShown: Column = "device"

// Makes a usable list of what the browser remembered, which can be nonsense, or from before a column existed.
// Such a column goes after the one that it usually follows.
export function arrange(saved: unknown): ColumnChoice[] {
    const found = new Map<Column, ColumnChoice>()
    for (const one of Array.isArray(saved) ? saved as Array<Partial<ColumnChoice> | null> : []) {
        const known = usualColumns.find(({ column }) => column === one?.column)
        if (known) {
            found.set(known.column, { column: known.column, shown: one?.shown !== false || known.column === alwaysShown })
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
