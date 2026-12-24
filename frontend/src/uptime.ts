// What the device page shows of a device's uptime. Nothing here touches the page.
import type { Period, Status } from "./api"

const DAY = 86_400_000
const SHORTEST_GAP = 60_000

export const windows = [
    { days: 1, name: "24 hours" },
    { days: 7, name: "7 days" },
    { days: 30, name: "30 days" },
    { days: 90, name: "90 days" },
]

// Rounded away from 0% and 100%, which mean never and always.
export function percentText(percent: number | null | undefined): string {
    if (percent === null || percent === undefined) {
        return "No data"
    }
    const tenths = percent > 50 ? Math.floor(percent * 10) : Math.ceil(percent * 10)
    return `${String(tenths / 10)}%`
}

export interface Span {
    status: Period["status"]
    from: number // milliseconds
    until: number
}

// The last days as periods without a gap: the time that the server left out is unknown.
export function spans(timeline: Period[], days: number, now: Date): Span[] {
    const all: Span[] = []
    const end = now.getTime()
    let at = end - days * DAY
    for (const period of timeline) {
        const from = Math.max(new Date(period.from).getTime(), at)
        const until = Math.min(new Date(period.until).getTime(), end)
        if (until <= from) {
            continue
        }
        if (from - at >= SHORTEST_GAP) {
            all.push({ status: "unknown", from: at, until: from })
        }
        all.push({ status: period.status, from, until })
        at = until
    }
    if (end - at >= SHORTEST_GAP) {
        all.push({ status: "unknown", from: at, until: end })
    }
    return all
}

export const BAR = 6 // the width of an hour in the device list, with the gap after it

// The outline of the hours that have a status. It differs in height as well as in colour.
export function bars(hours: Status[], status: Status): string {
    const shape = status === "offline" ? `13h${String(BAR - 1)}v7` : `0h${String(BAR - 1)}v20`
    return hours.map((hour, index) => hour === status ? `M${String(index * BAR)} ${shape}h-${String(BAR - 1)}z` : "").join("")
}
