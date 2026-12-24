// Dates as text.

const relative = new Intl.RelativeTimeFormat("en")
const units: Array<[Intl.RelativeTimeFormatUnit, number]> = [
    ["year", 365 * 86_400],
    ["month", 30 * 86_400],
    ["week", 7 * 86_400],
    ["day", 86_400],
    ["hour", 3600],
    ["minute", 60],
]

// "3 hours ago". A time slightly in the future, from a clock that differs, is "just now" too.
export function ago(time: string | null, now: Date): string {
    if (time === null) {
        return "Never"
    }
    const seconds = (now.getTime() - new Date(time).getTime()) / 1000
    for (const [unit, length] of units) {
        if (seconds >= length) {
            return relative.format(-Math.floor(seconds / length), unit)
        }
    }
    return "Just now"
}

// Made once, as that takes far longer than using it
const full = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "medium" })

export function exact(time: string | null): string {
    return time === null ? "Never" : full.format(new Date(time))
}

export function count(number: number, one: string, many = `${one}s`): string {
    return `${String(number)} ${number === 1 ? one : many}`
}

// SCAN_INTERVAL in words: "5 minutes after each scan", or its cron schedule as it is.
export function interval(text: string): string {
    const [, number, unit] = /^(\d+)([smh])$/.exec(text) ?? []
    if (number === undefined) {
        return text
    }
    return `${count(Number(number), unit === "s" ? "second" : unit === "m" ? "minute" : "hour")} after each scan`
}

// The app keeps MAC addresses in small letters, and shows them in capitals.
export function macText(mac: string | undefined): string {
    return mac?.toUpperCase() ?? ""
}

export function messageOf(error: unknown): string {
    return error instanceof Error ? error.message : String(error)
}
