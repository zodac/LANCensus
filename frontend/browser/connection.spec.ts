// What shows when the server is gone, in a real browser.
import { expect, test } from "@playwright/test"
import { problems, watchForProblems } from "./app"

watchForProblems()

test("without the server a countdown shows when it is tried again, and goes away once it answers", async ({ page }) => {
    await page.clock.install()
    await page.goto("/")
    await expect(page.locator("tbody tr:visible").first()).toBeVisible()
    await page.route("**/api/**", route => route.abort())
    await page.clock.runFor(61_000)
    const warning = page.locator(".warnings .problem")
    await expect(warning).toHaveText(/^LANCensus can't be reached\. Retrying in 0[01]:\d\d…$/)
    const before = await warning.textContent()
    await page.clock.runFor(5000)
    await expect(warning).not.toHaveText(before ?? "")
    await expect(page.locator("tbody tr:visible").first()).toBeVisible() // what was there stays
    await page.unroute("**/api/**")
    await page.clock.runFor(60_000)
    await expect(warning).toHaveCount(0)
    problems.length = 0 // the browser itself reports the failures
})

test("a change fetches only what it can have changed, and coming back at once fetches nothing", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:09", name: "Kettle" } })).json() as { id: number }
    const room = await (await request.post("/api/rooms", { data: { name: "Cellar" } })).json() as { id: number }
    await page.clock.install()
    let asked: string[] = []
    page.on("request", one => {
        if (one.method() === "GET" && one.url().includes("/api/")) {
            asked.push(new URL(one.url()).pathname)
        }
    })
    const own = `/api/devices/${String(added.id)}`
    const all = ["/api/device-types", "/api/devices", "/api/owners", "/api/rooms", "/api/status"]
    await page.goto(`/devices/${String(added.id)}`)
    await expect.poll(() => asked.includes(own)).toBe(true)
    asked = []
    await page.getByRole("button", { name: "Edit", exact: true }).click()
    await page.getByLabel("Name", { exact: true }).fill("Teapot")
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.locator("h1")).toHaveText("Teapot")
    await expect.poll(() => asked).toEqual(["/api/devices", own])

    await page.getByRole("link", { name: "Labels" }).click()
    asked = []
    await page.getByRole("button", { name: "Delete Cellar" }).click()
    await page.getByRole("button", { name: "Confirm deleting Cellar" }).click()
    await expect(page.getByRole("listitem").filter({ hasText: "Cellar" })).toHaveCount(0)
    expect(asked.sort()).toEqual(["/api/devices", "/api/rooms"])

    asked = []
    const comeBack = async (): Promise<void> => { await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange"))) }
    await comeBack()
    await page.clock.runFor(1000)
    expect(asked).toEqual([])
    await page.clock.runFor(15_000)
    await comeBack()
    await expect.poll(() => asked.sort()).toEqual(all)
    await request.delete(own)
    await request.delete(`/api/rooms/${String(room.id)}`)
})

test("each minute a page asks for the status, for the devices once a scan has finished, and for everything after 15 minutes", async ({ page }) => {
    let lastScan = "2026-01-02T03:04:05Z"
    let name = "Before"
    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...await response.json() as object, lastScan } })
    })
    const lastSeen = new Date().toISOString()
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const [first] = await response.json() as object[]
        await route.fulfill({ response, json: [{ ...first, name, lastSeen }] })
    })
    await page.clock.install()
    await page.goto("/")
    const shown = page.locator("tbody:not(.hidden-row) tr .name")
    await expect(shown).toHaveText("Before")
    const asked: string[] = []
    page.on("requestfinished", one => {
        const { pathname } = new URL(one.url())
        if (pathname.startsWith("/api/")) {
            asked.push(pathname)
        }
    })
    name = "After"
    for (let minute = 1; minute <= 3; minute++) {
        await page.clock.runFor(60_000)
        await expect.poll(() => asked).toEqual(Array.from({ length: minute }, () => "/api/status"))
    }
    await expect(page.locator("tbody:not(.hidden-row) td.lastSeen")).toHaveText("3 minutes ago") // which needs no request
    await expect(shown).toHaveText("Before")
    lastScan = "2026-01-02T03:09:05Z"
    asked.length = 0
    await page.clock.runFor(60_000)
    await expect(shown).toHaveText("After")
    await expect.poll(() => asked).toEqual(["/api/status", "/api/devices"])
    asked.length = 0
    await page.clock.fastForward(12 * 60_000)
    await expect.poll(() => [...asked].sort()).toEqual(["/api/device-types", "/api/devices", "/api/owners", "/api/rooms", "/api/status"])
})

test("a hidden tab only asks for the status, and for the devices once a scan has finished", async ({ page }) => {
    let lastScan = "2026-01-02T03:04:05Z"
    let known = true
    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...await response.json() as object, lastScan } })
    })
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const [first] = await response.json() as object[]
        await route.fulfill({ response, json: [{ ...first, known }] })
    })
    await page.clock.install()
    await page.goto("/")
    await expect(page.locator("tbody tr:visible")).toHaveCount(1)
    await expect(page).toHaveTitle("Tom & Jerry")
    await page.evaluate(() => { Object.defineProperty(document, "visibilityState", { value: "hidden" }) })
    const asked: string[] = []
    page.on("requestfinished", one => {
        const { pathname } = new URL(one.url())
        if (pathname.startsWith("/api/")) {
            asked.push(pathname)
        }
    })
    known = false
    await page.clock.runFor(60_000)
    await expect.poll(() => asked).toEqual(["/api/status"])
    await expect(page).toHaveTitle("Tom & Jerry")
    lastScan = "2026-01-02T03:09:05Z"
    await page.clock.runFor(60_000)
    await expect(page).toHaveTitle("Tom & Jerry (1 new device)")
    await expect.poll(() => asked).toEqual(["/api/status", "/api/status", "/api/devices"])
})
