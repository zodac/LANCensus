import { afterEach, expect, test, vi } from "vitest"
import { get, scanPorts } from "./api"

function answer(body: BodyInit, status = 200): void {
    vi.stubGlobal("fetch", () => Promise.resolve(new Response(body, { status, statusText: "Bad Gateway" })))
}

afterEach(() => {
    vi.unstubAllGlobals()
})

function inPieces(...pieces: string[]): ReadableStream<Uint8Array> {
    return new ReadableStream({
        start(controller): void {
            for (const piece of pieces) {
                controller.enqueue(new TextEncoder().encode(piece))
            }
            controller.close()
        },
    })
}

test("a port scan's lines are read however the network cuts them", async () => {
    answer(inPieces("{\"port\":2", "2}\n{\"port\":80}\n{\"checked\":90}\n{\"do", "ne\":true,\"saved\":true}\n"))
    const [ports, checked]: [number[], number[]] = [[], []]
    const on = {
        port: (port: number): void => { ports.push(port) },
        checked: (count: number): void => { checked.push(count) },
    }
    expect(await scanPorts(1, { from: 1, to: 100 }, new AbortController().signal, on)).toBe("saved")
    expect(ports).toEqual([22, 80])
    expect(checked).toEqual([90])
})

test("a port scan that is cut off isn't taken as finished", async () => {
    answer(inPieces("{\"port\":22}\n"))
    expect(await scanPorts(1, { from: 1, to: 100 }, new AbortController().signal, {})).toBe("cut off")
})

test("errors have a readable text, even from a proxy", async () => {
    answer("{\"error\":\"not found\"}", 404)
    await expect(get("/api/devices/9")).rejects.toThrow("Not found")
    answer("<html>", 502)
    await expect(get("/api/devices")).rejects.toThrow("The server answered 502 Bad Gateway")
    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("Failed to fetch")))
    await expect(get("/api/devices")).rejects.toThrow("LANCensus can't be reached")
})

test("a port scan of a device that isn't online finishes without being saved", async () => {
    answer(inPieces("{\"done\":true,\"saved\":false}\n"))
    expect(await scanPorts(1, { from: 1, to: 100 }, new AbortController().signal, {})).toBe("not saved")
})
