// How the device list looks and moves, in a real browser.
import { expect, test, type Locator } from "@playwright/test"
import { devices, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

test("only the uptime is wider than it needs, and every row is as high", async ({ page, request }) => {
    const ids: number[] = []
    for (const [mac, name] of [["00:11:22:00:00:B1", "Named"], ["00:11:22:00:00:B2", ""], ["00:11:22:00:00:B3", ""]] as const) {
        ids.push((await (await request.post("/api/devices", { data: { mac, name } })).json() as FoundDevice).id)
    }
    await request.patch(`/api/devices/${String(ids[2])}`, { data: { known: false } })
    await page.setViewportSize({ width: 1920, height: 1000 })
    await page.goto("/")
    await page.getByLabel("Search devices").fill("00:11:22:00:00:B")
    const rows = page.locator("tbody:not(.hidden-row) tr")
    await expect(rows).toHaveCount(3)
    await expect(rows.getByRole("button", { name: /^New/ })).toHaveCount(1)
    expect(new Set(await rows.evaluateAll(all => all.map(row => row.getBoundingClientRect().height))).size).toBe(1)
    // The status always has a text of the same width
    const status = await page.locator("th.column").filter({ hasText: "Status" }).boundingBox()
    expect(status?.width).toBeLessThan(120)
    expect((await page.locator("th.column").filter({ hasText: "Uptime" }).boundingBox())?.width).toBeGreaterThan(300)
    for (const id of ids) {
        await request.delete(`/api/devices/${String(id)}`)
    }
})

test("a new device without a name is as high as the others, also where the columns have little room", async ({ page, request }) => {
    const long = "A name that is much too long"
    const created = async (path: string, data: object): Promise<number> => (await (await request.post(path, { data })).json() as { id: number }).id
    const named = await created("/api/devices", { mac: "00:11:22:00:00:B4", name: "Named" })
    const unnamed = await created("/api/devices", { mac: "00:11:22:00:00:B5" })
    const owner = await created("/api/owners", { name: long })
    const room = await created("/api/rooms", { name: long })
    await request.patch(`/api/devices/${String(named)}`, { data: { ownerId: owner, roomId: room, vendorName: long } })
    await request.patch(`/api/devices/${String(unnamed)}`, { data: { known: false } })
    await page.goto("/")
    await page.getByLabel("Search devices").fill("00:11:22:00:00:B")
    const rows = page.locator("tbody:not(.hidden-row) tr")
    await expect(rows).toHaveCount(2)
    for (const width of [1024, 1280, 1920]) {
        await page.setViewportSize({ width, height: 800 })
        expect(new Set(await rows.evaluateAll(all => all.map(row => row.getBoundingClientRect().height))).size, String(width)).toBe(1)
    }
    for (const path of [`devices/${String(named)}`, `devices/${String(unnamed)}`, `owners/${String(owner)}`, `rooms/${String(room)}`]) {
        await request.delete(`/api/${path}`)
    }
})

test("the menus only offer what a device has", async ({ page, request }) => {
    const owner = await (await request.post("/api/owners", { data: { name: "Nobody's" } })).json() as { id: number }
    await page.goto("/")
    await expect(page.locator("tbody tr:visible").first()).toBeVisible()
    await expect(page.getByRole("button", { name: /^Owner: / })).toHaveCount(0)
    const [first] = await devices(request)
    await request.patch(`/api/devices/${String(first?.id)}`, { data: { ownerId: owner.id } })
    await page.reload()
    await page.getByRole("button", { name: "Owner: All owners" }).click()
    await expect(page.getByRole("option")).toHaveText(["All owners", "No owner", "Nobody's"])
    await expect(page.getByRole("option").locator(".pill")).toHaveClass([/all/, /unset/, /colour-/])
    await request.delete(`/api/owners/${String(owner.id)}`)
})

test("the tabs slide and the pages open with an animation, unless the browser asks for none", async ({ page }) => {
    await page.goto("/")
    const count = async (): Promise<number> => await page.evaluate(() => (window as unknown as { animated: number }).animated)
    await page.evaluate(() => {
        const watched = window as unknown as { animated: number }
        const animate = Element.prototype.animate
        watched.animated = 0
        Element.prototype.animate = function (...how): Animation {
            watched.animated++
            return animate.apply(this, how)
        }
    })
    await page.getByRole("group", { name: "Show" }).getByRole("button", { name: "Online" }).click()
    expect(await count()).toBe(1)
    await page.getByRole("link", { name: "Labels" }).click()
    await expect(page.locator("h1")).toHaveText("Labels")
    expect(await count()).toBe(2)
    await page.emulateMedia({ reducedMotion: "reduce" })
    await page.getByRole("link", { name: "Devices", exact: true }).click()
    await page.getByRole("group", { name: "Show" }).getByRole("button", { name: "All" }).click()
    expect(await count()).toBe(2)
})

test("a column of labels is hidden if no device has one, whatever the filters show, but can be ticked", async ({ page }) => {
    let roomId: number | null = null
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const found = await response.json() as object[]
        await route.fulfill({ response, json: found.map((device, index) => ({ ...device, ownerId: null, roomId: index === 0 ? roomId : null })) })
    })
    const header = (name: string): Locator => page.locator("th.column").filter({ hasText: name })
    await page.goto("/")
    await expect(header("Status")).toHaveCount(1)
    await expect(header("Owner")).toHaveCount(0)
    await expect(header("Room")).toHaveCount(0)
    roomId = 1
    await page.reload()
    await expect(header("Room")).toHaveCount(1)
    await page.getByLabel("Search devices").fill("no such device")
    await expect(page.getByText("No matches")).toBeVisible()
    await expect(header("Room")).toHaveCount(1)

    await page.getByRole("button", { name: "Columns" }).click()
    const owner = page.getByRole("group", { name: "Columns" }).getByLabel("Owner", { exact: true })
    await expect(owner).not.toBeChecked()
    await owner.check()
    await expect(header("Owner")).toHaveCount(1)
    await page.reload()
    await expect(header("Owner")).toHaveCount(1)
})

test("no page and no refresh changes the columns' widths, but opening the table again does", async ({ page }) => {
    let vendor = "iiiiiiiiiiiiiiiiiiiiiiii"
    let status = "online"
    await page.clock.install()
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const [first] = await response.json() as object[]
        const many = Array.from({ length: 60 }, (_, index) => ({
            ...first, id: 1000 + index, name: `Device ${String(index)}`, ip: `192.0.2.${String(index + 1)}`, status,
            // Fewer letters than all others, but wider, and only on the last page
            vendorName: index === 59 ? "WWWWWWWWWWWWWWWWWWWW" : vendor,
        }))
        await route.fulfill({ response, json: many })
    })
    await page.setViewportSize({ width: 1920, height: 1000 })
    await page.goto("/")
    const rows = page.locator("tbody:not(.hidden-row) tr")
    const widths = async (): Promise<number[]> => await page.locator("thead th").evaluateAll(cells => cells.map(cell => cell.getBoundingClientRect().width))
    const vendorWidth = async (): Promise<number> => (await page.locator("th.column").filter({ hasText: "Vendor" }).boundingBox())?.width ?? 0
    await expect(rows).toHaveCount(25)
    await page.evaluate(async () => { await document.fonts.ready })
    const before = await widths()
    const vendorBefore = await vendorWidth()
    for (const left of [25, 10]) {
        await page.getByRole("button", { name: "Next page" }).click()
        await expect(rows).toHaveCount(left)
        expect(await widths()).toEqual(before)
    }
    const widest = rows.last().locator("td.vendor span")
    await expect(widest).toHaveText(/^W+$/)
    expect(await widest.evaluate(text => text.scrollWidth > text.clientWidth)).toBe(false)

    vendor = "A vendor with a name that is a lot longer than it was before"
    status = "unknown"
    await page.clock.fastForward(16 * 60_000)
    await expect(rows.first().locator("td.vendor")).toHaveText(vendor)
    await expect(rows.first().locator("td.status")).toHaveText("Unknown")
    expect(await widths()).toEqual(before)
    await page.getByRole("link", { name: "Labels" }).click()
    await page.getByRole("link", { name: "Devices", exact: true }).click()
    await expect(rows.first()).toBeVisible()
    expect(await vendorWidth()).toBeGreaterThan(vendorBefore + 50)
})

test("ticking a row moves nothing, and Escape unticks all without a ring", async ({ page, request }) => {
    const ids: number[] = []
    for (const mac of ["00:11:22:00:00:D1", "00:11:22:00:00:D2"]) {
        ids.push((await (await request.post("/api/devices", { data: { mac, name: `Ticked ${mac}` } })).json() as FoundDevice).id)
    }
    try {
        for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 800 }, { width: 320, height: 800 }]) {
            await page.setViewportSize(size)
            await page.goto("/?search=ticked")
            const rows = page.locator("tbody:not(.hidden-row) tr")
            await expect(rows).toHaveCount(2)
            const places = (): Promise<number[]> => rows.evaluateAll(all => all.map(row => row.getBoundingClientRect().top))
            const before = await places()
            const bar = page.getByRole("group", { name: "Selected devices" })
            const boxes = rows.getByRole("checkbox")
            await boxes.first().click()
            await boxes.last().click()
            await expect(bar).toContainText("2 selected")
            await expect(bar).toBeInViewport({ ratio: 1 })
            expect(await places()).toEqual(before)

            // Only the dialog closes
            await bar.getByRole("button", { name: "Delete" }).click()
            await expect(page.getByRole("dialog")).toBeVisible()
            await page.keyboard.press("Escape")
            await expect(page.getByRole("dialog")).toHaveCount(0)
            await expect(bar).toContainText("2 selected")

            await boxes.last().click()
            await page.keyboard.press("Escape")
            await expect(bar).toHaveCount(0)
            await expect(rows.locator("input:checked")).toHaveCount(0)
            await expect(rows.locator("input:focus")).toHaveCount(0)
            expect(await places()).toEqual(before)
        }
    } finally {
        for (const id of ids) {
            await request.delete(`/api/devices/${String(id)}`)
        }
    }
})

test("a slash goes to the search, and Escape empties it", async ({ page }) => {
    for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 800 }]) {
        await page.setViewportSize(size)
        await page.goto("/")
        await expect(page.locator("tbody:not(.hidden-row) tr").first()).toBeVisible()
        const box = page.getByLabel("Search devices")
        await page.keyboard.press("/")
        await expect(box).toBeFocused()
        await expect(box).toHaveValue("")
        await page.keyboard.type("a/b")
        await expect(box).toHaveValue("a/b")
        await page.keyboard.press("Escape")
        await expect(box).toHaveValue("")
        await expect(box).toBeFocused()
    }
    // Not behind a dialog
    await page.getByRole("button", { name: "Add device" }).click()
    await page.getByRole("dialog").getByRole("button", { name: "Cancel" }).focus()
    await page.keyboard.press("/")
    await expect(page.getByRole("dialog").getByRole("button", { name: "Cancel" })).toBeFocused()
})

test("Shift and a click ticks and unticks every row between", async ({ page, request }) => {
    const ids: number[] = []
    for (const end of ["1", "2", "3", "4", "5"]) {
        ids.push((await (await request.post("/api/devices", { data: { mac: `00:11:22:00:00:E${end}`, name: `Range ${end}` } })).json() as FoundDevice).id)
    }
    try {
        await page.goto("/?search=range")
        const boxes = page.locator("tbody:not(.hidden-row) tr").getByRole("checkbox")
        await expect(boxes).toHaveCount(5)
        const states = (): Promise<boolean[]> => boxes.evaluateAll(all => all.map(box => (box as HTMLInputElement).checked))
        // Without one before it, it is a click like any other
        await boxes.nth(3).click({ modifiers: ["Shift"] })
        expect(await states()).toEqual([false, false, false, true, false])
        await boxes.nth(1).click({ modifiers: ["Shift"] })
        expect(await states()).toEqual([false, true, true, true, false])
        await boxes.nth(2).click({ modifiers: ["Shift"] })
        expect(await states()).toEqual([false, false, false, true, false])
        // Beside the box, on its label
        await page.locator("tbody:not(.hidden-row) .tick label").nth(4).click({ modifiers: ["Shift"], position: { x: 2, y: 2 } })
        expect(await states()).toEqual([false, false, true, true, true])
        expect(await page.evaluate(() => getSelection()?.isCollapsed)).toBe(true)
    } finally {
        for (const id of ids) {
            await request.delete(`/api/devices/${String(id)}`)
        }
    }
})

test("a row opens in a new tab as a link does", async ({ page, context }) => {
    await page.goto("/")
    const cell = page.locator("tbody:not(.hidden-row) tr").first().locator("td.status")
    for (const how of [{ modifiers: ["ControlOrMeta" as const] }, { button: "middle" as const }]) {
        const opened = context.waitForEvent("page")
        await cell.click({ ...how, position: { x: 2, y: 2 } })
        const other = await opened
        await expect(other).toHaveURL(/\/devices\/\d+$/)
        await other.close()
        await expect(page).toHaveURL(/\/$/)
    }
    await cell.click({ position: { x: 2, y: 2 } })
    await expect(page).toHaveURL(/\/devices\/\d+$/)
})

test("the MAC address of a new device only takes its digits, and gets its colons", async ({ page }) => {
    await page.goto("/")
    await page.getByRole("button", { name: "Add device" }).click()
    const field = page.getByLabel("MAC address", { exact: true })
    const add = page.getByRole("dialog").getByRole("button", { name: "Add", exact: true })
    await field.pressSequentially("00g1:1-22zzaabb")
    await expect(field).toHaveValue("00:11:22:AA:BB")
    await expect(add).toBeDisabled()
    const rest = page.locator(".mac-field .rest")
    await expect(rest).toHaveText(":CC")
    await field.pressSequentially("ccdd")
    await expect(field).toHaveValue("00:11:22:AA:BB:CC")
    await expect(add).toBeEnabled()
    await expect(rest).toHaveText("")
    // Each key takes a digit in the end, also beside a colon
    for (let digit = 0; digit < 12; digit++) {
        await field.press("Backspace")
    }
    await expect(field).toHaveValue("")
    await field.pressSequentially("001122")
    await field.press("Home")
    for (const [key, left] of [["ArrowRight", "00:11:22"], ["ArrowRight", "00:11:22"], ["Delete", "00:11:22"], ["Delete", "00:12:2"], ["f", "00:F1:22"]] as const) {
        await field.press(key)
        await expect(field).toHaveValue(left)
    }
})
