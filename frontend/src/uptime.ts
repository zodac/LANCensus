// What the device page shows of a device's uptime. Nothing here touches the page.
import type { Hour, Uptime } from "./api"

const HOUR = 3_600_000
const SHORTEST_GAP = 60_000 // as in the server's hours: how long a device must be offline to spoil a bar

// hours: how long a bar is. It divides a day, so that the bars begin at the same times each day.
export const windows = [
    { days: 1, name: "24 hours", hours: 1, bar: "an hour" },
    { days: 7, name: "7 days", hours: 2, bar: "2 hours" },
    { days: 30, name: "30 days", hours: 6, bar: "6 hours" },
    { days: 90, name: "90 days", hours: 24, bar: "a day" },
]

// Rounded away from 0% and 100%, which mean never and always.
export function percentText(percent: number | null | undefined): string {
    if (percent === null || percent === undefined) {
        return "No data"
    }
    const tenths = percent > 50 ? Math.floor(percent * 10) : Math.ceil(percent * 10)
    return `${String(tenths / 10)}%`
}

export interface Block {
    status: Hour
    from: number // milliseconds
    until: number
}

// The last days in blocks of some hours of the browser's clock. The last block is the current one, up to now. A failed scan only shows where
// nothing else is known.
export function blocks({ timeline, failures }: Pick<Uptime, "timeline" | "failures">, days: number, hours: number, now: Date): Block[] {
    const periods = timeline.map(({ status, from, until }) => ({ status, from: new Date(from).getTime(), until: new Date(until).getTime() }))
    const failed = failures.map(({ from, until }) => ({ from: new Date(from).getTime(), until: new Date(until).getTime() }))
    const end = new Date(now)
    end.setHours((Math.floor(now.getHours() / hours) + 1) * hours, 0, 0, 0)
    const count = days * 24 / hours
    const edge = (back: number): number => {
        if (hours === 1) {
            return end.getTime() - back * HOUR // each lasts an hour, also when the clock changes
        }
        const at = new Date(end)
        at.setHours(at.getHours() - back * hours)
        return at.getTime()
    }
    return Array.from({ length: count }, (_, index) => {
        const from = edge(count - index)
        const until = Math.min(edge(count - index - 1), now.getTime())
        const total = (status: "online" | "offline"): number => periods
            .filter(period => period.status === status)
            .reduce((sum, period) => sum + Math.max(Math.min(period.until, until) - Math.max(period.from, from), 0), 0)
        const online = total("online")
        const offline = total("offline")
        if (online > 0) {
            return { status: offline >= SHORTEST_GAP ? "partial" : "online", from, until }
        }
        if (offline > 0) {
            return { status: "offline", from, until }
        }
        return { status: failed.some(one => one.until >= from && one.from < until) ? "failed" : "unknown", from, until }
    })
}

export const BAR = 6 // the width of a bar, with the gap after it

export type Bar = Exclude<Hour, "unknown"> // which is a gap

const shapes: Record<Bar, [top: number, height: number]> = { online: [0, 20], partial: [6, 14], offline: [13, 7], failed: [10, 10] }

// The outline of the bars that have a status. It differs in height as well as in colour.
export function bars(all: Hour[], status: Bar): string {
    const [top, height] = shapes[status]
    const shape = `${String(top)}h${String(BAR - 1)}v${String(height)}`
    return all.map((one, index) => one === status ? `M${String(index * BAR)} ${shape}h-${String(BAR - 1)}z` : "").join("")
}
