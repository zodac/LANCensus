import { expect, test } from "vitest"
import { arrange, move, usualColumns, type ColumnChoice } from "./columns"

const names = (columns: ColumnChoice[]): string => columns.map(({ column, shown }) => shown ? column : `(${column})`).join(" ")

test("a column moves before another, or to the end", () => {
    expect(names(move(usualColumns, "status", "owner"))).toBe("device deviceType status owner room ip vendor uptime lastSeen")
    expect(names(move(usualColumns, "device", "ip"))).toBe("deviceType owner room device ip vendor status uptime lastSeen")
    expect(names(move(usualColumns, "owner", undefined))).toBe("device deviceType room ip vendor status uptime lastSeen owner")
    expect(move(usualColumns, "owner", "owner")).toBe(usualColumns)
})

test("remembered columns are repaired", () => {
    expect(arrange(undefined)).toEqual(usualColumns)
    expect(arrange("nonsense")).toEqual(usualColumns)
    const saved = [{ column: "ip", shown: false }, null, { column: "gone", shown: true }, { column: "device", shown: false }, { column: "ip", shown: false }]
    expect(names(arrange(saved))).toBe("(ip) vendor status uptime lastSeen device deviceType owner room")
    // From before the device type had a column
    expect(arrange(usualColumns.filter(({ column }) => column !== "deviceType"))).toEqual(usualColumns)
})
