import { describe, expect, it } from "vitest"
import { listAddress, readAddress } from "./address"

const none = { tab: "all" as const, deviceType: [], owner: [], room: [], target: [] }

describe("the device list's address", () => {
    it("has only what is searched or filtered", () => {
        expect(listAddress({ filters: none, query: " " })).toBe("/")
        expect(listAddress({ filters: { ...none, tab: "offline", room: ["2", "none"] }, query: "a&b " })).toBe("/?show=offline&search=a%26b&room=2&room=none")
    })

    it("is read as it was written", () => {
        const view = { filters: { tab: "new" as const, deviceType: ["1"], owner: ["none", "3"], room: [], target: ["eth0:192.168.1.0/24"] }, query: "é + /" }
        expect(readAddress(listAddress(view).slice(1))).toEqual(view)
    })

    it("can hold nonsense", () => {
        expect(readAddress("?show=everything&room=&owner=1&owner=1&sign-in=out")).toEqual({ filters: { ...none, owner: ["1"] }, query: "" })
    })
})
