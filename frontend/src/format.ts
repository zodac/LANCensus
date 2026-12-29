// Dates as text.

const units: Array<[string, number]> = [
    ["year", 365 * 86_400],
    ["month", 30 * 86_400],
    ["week", 7 * 86_400],
    ["day", 86_400],
    ["hour", 3600],
    ["minute", 60],
]

// "3 hours", or undefined for less than a minute. So is a time slightly in the future, from a clock that differs.
function lengthSince(time: string, now: Date): string | undefined {
    const seconds = (now.getTime() - new Date(time).getTime()) / 1000
    const [unit, length] = units.find(one => seconds >= one[1]) ?? []
    return unit === undefined || length === undefined ? undefined : count(Math.floor(seconds / length), unit)
}

// "3 hours ago"
export function ago(time: string | null, now: Date): string {
    if (time === null) {
        return "Never"
    }
    const length = lengthSince(time, now)
    return length === undefined ? "Just now" : `${length} ago`
}

// "3 hours", for what still goes on
export function lasting(since: string, now: Date): string {
    return lengthSince(since, now) ?? "Less than a minute"
}

// Made once, as that takes far longer than using it
const full = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "medium", hourCycle: "h23" })

// The time alone. The browser's language chooses the format, but always with 24 hours.
export const clock = new Intl.DateTimeFormat(undefined, { timeStyle: "short", hourCycle: "h23" })

export function exact(time: string | null): string {
    return time === null ? "Never" : full.format(new Date(time))
}

export function count(number: number, one: string, many = `${one}s`): string {
    return `${String(number)} ${number === 1 ? one : many}`
}

// "01:05", for a countdown
export function minutesAndSeconds(milliseconds: number): string {
    const seconds = Math.max(0, Math.ceil(milliseconds / 1000))
    return [Math.floor(seconds / 60), seconds % 60].map(part => String(part).padStart(2, "0")).join(":")
}

// The parts of a scan interval such as 5m. A cron schedule has none.
export function lengthOfTime(text: string): { amount: number, unit: string } | undefined {
    const [, amount, unit] = /^(\d+)([smh])$/.exec(text) ?? []
    return amount === undefined || unit === undefined ? undefined : { amount: Number(amount), unit }
}

// The app keeps MAC addresses in small letters, and shows them in capitals.
export function macText(mac: string | undefined): string {
    return mac?.toUpperCase() ?? ""
}

const MAC_DIGITS = 12

export function isWholeMac(text: string): boolean {
    return text.replaceAll(":", "").length === MAC_DIGITS
}

// What a field for a MAC address shows after each change: only its digits, with the colons between them, and where the cursor then is.
export function typedMac(text: string, cursor: number): { text: string, cursor: number } {
    const digits = (some: string): string => some.replace(/[^\da-f]/gi, "").slice(0, MAC_DIGITS)
    const withColons = (some: string): string => macText(some.match(/..?/g)?.join(":"))
    return { text: withColons(digits(text)), cursor: withColons(digits(text.slice(0, cursor))).length }
}

export function messageOf(error: unknown): string {
    return error instanceof Error ? error.message : String(error)
}

// A price as the browser's language writes it, such as $1,299.00. It is never NZ$, as all prices are in the one currency of an inventory.
export function price(value: string, currency: string): string {
    return currency === "" ? value : new Intl.NumberFormat(undefined, { style: "currency", currency, currencyDisplay: "narrowSymbol" }).format(Number(value))
}

function isWebAddress(text: string): boolean {
    return /^https?:\/\/\S+$/i.test(text) && URL.canParse(text)
}

// The address that a text links to as a whole, as in Homebox: a web address, or [text](address). No other kind of address may become a link, as it
// could be a script
export function linkOf(text: string): string | undefined {
    const address = /^\[.+\]\((.+)\)$/.exec(text)?.[1] ?? text
    return isWebAddress(address) ? address : undefined
}

export function shorten(text: string, longest: number): string {
    const letters = [...text]
    return letters.length > longest ? `${letters.slice(0, longest).join("").trimEnd()}…` : text
}
