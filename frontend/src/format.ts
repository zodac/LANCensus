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

export function exact(time: string | null): string {
    return time === null ? "Never" : new Date(time).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "medium" })
}

export function count(number: number, one: string, many = `${one}s`): string {
    return `${String(number)} ${number === 1 ? one : many}`
}

export function messageOf(error: unknown): string {
    return error instanceof Error ? error.message : String(error)
}
