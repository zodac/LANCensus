import { expect, test } from "vitest"
import { lengthOfTime, macText } from "./format"

test("a scan lengthOfTime is a number and a unit, and a cron schedule isn't", () => {
    expect(lengthOfTime("30s")).toEqual({ amount: 30, unit: "s" })
    expect(lengthOfTime("24h")).toEqual({ amount: 24, unit: "h" })
    expect(lengthOfTime("@hourly")).toBeUndefined()
    expect(lengthOfTime("*/15 * * * *")).toBeUndefined()
})

test("a MAC address is shown in capitals", () => {
    expect(macText("9c:05:d6:10:20:0a")).toBe("9C:05:D6:10:20:0A")
    expect(macText(undefined)).toBe("")
})
