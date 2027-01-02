import { afterEach, expect, test, vi } from "vitest"
import { get } from "./api"

function answer(body: BodyInit, status = 200): void {
    vi.stubGlobal("fetch", () => Promise.resolve(new Response(body, { status, statusText: "Bad Gateway" })))
}

afterEach(() => {
    vi.unstubAllGlobals()
})

test("errors have a readable text, even from a proxy", async () => {
    answer("{\"error\":\"not found\"}", 404)
    await expect(get("/api/devices/9")).rejects.toThrow("Not found")
    answer("<html>", 502)
    await expect(get("/api/devices")).rejects.toThrow("The server answered 502 Bad Gateway")
    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("Failed to fetch")))
    await expect(get("/api/devices")).rejects.toThrow("LANCensus can't be reached")
})
