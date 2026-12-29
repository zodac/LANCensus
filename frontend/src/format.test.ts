import { expect, test } from "vitest"
import { clock, exact, isWholeMac, lengthOfTime, macText, minutesAndSeconds, typedMac } from "./format"

test("a scan lengthOfTime is a number and a unit, and a cron schedule isn't", () => {
    expect(lengthOfTime("30s")).toEqual({ amount: 30, unit: "s" })
    expect(lengthOfTime("24h")).toEqual({ amount: 24, unit: "h" })
    expect(lengthOfTime("@hourly")).toBeUndefined()
    expect(lengthOfTime("*/15 * * * *")).toBeUndefined()
})

test("times have 24 hours, also around midnight", () => {
    const at = (hour: number): Date => new Date(2026, 2, 10, hour, 5, 9)
    expect(exact(at(15).toISOString())).toContain("15:05:09")
    expect(exact(at(0).toISOString())).toContain("00:05:09")
    expect(clock.format(at(15))).toBe("15:05")
    expect(clock.format(at(0))).toBe("00:05")
})

test("a MAC address is shown in capitals", () => {
    expect(macText("9c:05:d6:10:20:0a")).toBe("9C:05:D6:10:20:0A")
    expect(macText(undefined)).toBe("")
})

test("a MAC address gets its colons while it is typed, and nothing else fits in", () => {
    const typed = (text: string): string => typedMac(text, text.length).text
    expect(["", "a", "ab", "abc", "ab:", "xyz-!", "é1"].map(typed)).toEqual(["", "A", "AB", "AB:C", "AB", "", "1"])
    for (const text of ["9c05d610200a", " 9C-05-D6-10-20-0A ", "9c05.d610.200a", "9c:05:d6:10:20:0a:ff"]) {
        expect(typed(text)).toBe("9C:05:D6:10:20:0A")
    }
    // The cursor stays behind the same digit
    expect(typedMac("9Cf:05", 3)).toEqual({ text: "9C:F0:5", cursor: 4 })
    expect(typedMac("9C05", 2)).toEqual({ text: "9C:05", cursor: 2 })
    expect(isWholeMac("9C:05:D6:10:20:0A")).toBe(true)
    expect(isWholeMac("9C:05:D6:10:20:0")).toBe(false)
})

test("a countdown has minutes and seconds, and ends at zero", () => {
    expect([60_000, 59_001, 5000, 1, 0, -10].map(minutesAndSeconds)).toEqual(["01:00", "01:00", "00:05", "00:01", "00:00", "00:00"])
})
