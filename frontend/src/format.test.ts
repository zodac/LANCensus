import { expect, test } from "vitest"
import { interval, macText } from "./format"

test("a scan interval is put in words, and a cron schedule stays as it is", () => {
    expect(interval("30s")).toBe("30 seconds after each scan")
    expect(interval("1m")).toBe("1 minute after each scan")
    expect(interval("24h")).toBe("24 hours after each scan")
    expect(interval("@hourly")).toBe("@hourly")
    expect(interval("*/15 * * * *")).toBe("*/15 * * * *")
})

test("a MAC address is shown in capitals", () => {
    expect(macText("9c:05:d6:10:20:0a")).toBe("9C:05:D6:10:20:0A")
    expect(macText(undefined)).toBe("")
})
