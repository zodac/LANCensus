import { expect, test } from "vitest"
import type { Hour, Period } from "./api"
import { bars, blocks, percentText, windows } from "./uptime"

test("only always is 100%, and only never is 0%", () => {
    expect(percentText(100)).toBe("100%")
    expect(percentText(99.99)).toBe("99.9%")
    expect(percentText(45.96)).toBe("46%")
    expect(percentText(0.01)).toBe("0.1%")
    expect(percentText(0)).toBe("0%")
    expect(percentText(null)).toBe("No data")
})

test("a block is online, partly online, offline or unknown, and the last one ends now", () => {
    const now = new Date(2026, 2, 10, 12, 30)
    const at = (hour: number, minute = 0, second = 0): string => new Date(2026, 2, 10, hour, minute, second).toISOString()
    const timeline: Period[] = [
        { status: "online", from: at(0), until: at(6) },
        { status: "offline", from: at(6), until: at(6, 0, 30) }, // too short to count
        { status: "online", from: at(6, 0, 30), until: at(8, 59) },
        { status: "offline", from: at(8, 59), until: at(10) },
        { status: "online", from: at(11, 30), until: at(12, 30) }, // and unknown before that
    ]
    const all = blocks({ timeline, failures: [] }, 1, 1, now)
    expect(all).toHaveLength(24)
    expect(all.slice(-7).map(block => block.status)).toEqual(["online", "online", "partial", "offline", "unknown", "online", "online"])
    expect(all[0]).toEqual({ status: "unknown", from: new Date(2026, 2, 9, 13).getTime(), until: new Date(2026, 2, 9, 14).getTime() })
    expect(all.at(-1)).toEqual({ status: "online", from: new Date(2026, 2, 10, 12).getTime(), until: now.getTime() })
})

test("a failed scan shows where nothing else is known", () => {
    const at = (hour: number, minute = 0): string => new Date(2026, 2, 10, hour, minute).toISOString()
    const failures = [{ from: at(6, 50), until: at(8, 10) }, { from: at(10, 5), until: at(10, 5) }] // the second is a single scan
    const all = blocks({ timeline: [{ status: "offline", from: at(5), until: at(7) }], failures }, 1, 1, new Date(2026, 2, 10, 11, 30))
    expect(all.slice(-6).map(block => block.status)).toEqual(["offline", "failed", "failed", "unknown", "failed", "unknown"])
})

test("longer blocks follow the clock and have no gaps, also when it changes", () => {
    const now = new Date(2026, 9, 27, 13, 5)
    for (const { days, hours } of windows) {
        const all = blocks({ timeline: [], failures: [] }, days, hours, now)
        expect(all).toHaveLength(days * 24 / hours)
        expect(all.every((block, index) => index === 0 || block.from === all[index - 1]?.until)).toBe(true)
        expect(all.every(block => new Date(block.from).getHours() % hours === 0)).toBe(true)
        expect(all.at(-1)?.until).toBe(now.getTime())
    }
})

test("a bar has the shape of its status", () => {
    const hours: Hour[] = ["offline", "unknown", "online", "online", "partial", "failed"]
    expect(bars(hours, "online")).toBe("M12 0h5v20h-5zM18 0h5v20h-5z")
    expect(bars(hours, "offline")).toBe("M0 13h5v7h-5z")
    expect(bars(hours, "failed")).toBe("M30 10h5v10h-5z")
    expect(bars(hours, "partial")).toBe("M24 6h5v14h-5z")
    expect(bars([], "online")).toBe("")
})
