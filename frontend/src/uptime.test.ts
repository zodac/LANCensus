import { expect, test } from "vitest"
import { percentText, spans } from "./uptime"

test("only always is 100%, and only never is 0%", () => {
    expect(percentText(100)).toBe("100%")
    expect(percentText(99.99)).toBe("99.9%")
    expect(percentText(45.96)).toBe("46%")
    expect(percentText(0.01)).toBe("0.1%")
    expect(percentText(0)).toBe("0%")
    expect(percentText(null)).toBe("No data")
})

test("time that wasn't scanned is unknown, and the window cuts what is older", () => {
    const now = new Date("2026-03-10T12:00:00Z")
    const at = (text: string): number => new Date(text).getTime()
    expect(spans([], 1, now)).toEqual([{ status: "unknown", from: at("2026-03-09T12:00:00Z"), until: now.getTime() }])
    expect(spans([
        { status: "offline", from: "2026-03-01T00:00:00Z", until: "2026-03-02T00:00:00Z" },
        { status: "online", from: "2026-03-08T00:00:00Z", until: "2026-03-09T18:00:00Z" },
        { status: "offline", from: "2026-03-09T20:00:00Z", until: "2026-03-10T12:00:01Z" },
    ], 1, now)).toEqual([
        { status: "online", from: at("2026-03-09T12:00:00Z"), until: at("2026-03-09T18:00:00Z") },
        { status: "unknown", from: at("2026-03-09T18:00:00Z"), until: at("2026-03-09T20:00:00Z") },
        { status: "offline", from: at("2026-03-09T20:00:00Z"), until: now.getTime() },
    ])
})
