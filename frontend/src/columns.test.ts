import { expect, test } from "vitest"
import { arrange, move, usualColumns, type ColumnChoice } from "./columns"

const names = (columns: ColumnChoice[]): string => columns.map(({ column, shown }) => shown ? column : `(${column})`).join(" ")

test("a column moves before another, or to the end", () => {
    expect(names(move(usualColumns, "status", "owner"))).toBe("device status owner room ip vendor uptime lastSeen")
    expect(names(move(usualColumns, "device", "ip"))).toBe("owner room device ip vendor status uptime lastSeen")
    expect(names(move(usualColumns, "owner", undefined))).toBe("device room ip vendor status uptime lastSeen owner")
    expect(move(usualColumns, "owner", "owner")).toBe(usualColumns)
})

test("remembered columns are repaired", () => {
    expect(arrange(undefined)).toEqual(usualColumns)
    expect(arrange("nonsense")).toEqual(usualColumns)
    const saved = [{ column: "ip", shown: false }, null, { column: "gone", shown: true }, { column: "device", shown: false }, { column: "ip", shown: false }]
    expect(names(arrange(saved))).toBe("(ip) device owner room vendor status uptime lastSeen")
})
