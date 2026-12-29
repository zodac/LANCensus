// The device list's address, the way back to it, and what copies and counts.
import { expect, test, type Page } from "@playwright/test"
import { devices, fillLabels, sidewaysScroll, watchForProblems } from "./app"

watchForProblems()

// Answers with this many devices, of which every third is offline and the first two are new.
async function many(page: Page, number: number, change: object = {}): Promise<void> {
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const [model] = await response.json() as object[]
        await route.fulfill({ response, json: Array.from({ length: number }, (_, index) => ({
            ...model, id: 1000 + index, name: `Device ${String(index)}`, ip: `192.0.2.${String(index + 1)}`, status: index % 3 === 0 ? "offline" : "online", known: index > 1, ...change,
        })) })
    })
    await page.route(/\/api\/devices\/\d+$/, route => route.fulfill({ json: { uptime: { percentages: [], timeline: [], failures: [] } } }))
}

const rows = "tbody:not(.hidden-row) tr"

test("the arrow of a device goes back to where the list was", async ({ page }) => {
    await many(page, 60)
    await page.goto("/")
    await page.getByRole("button", { name: "Next page" }).click()
    await expect(page.locator(rows).first()).toContainText("Device 25")
    await page.evaluate(() => { scrollTo({ top: 500, behavior: "instant" }) })
    await page.getByRole("link", { name: "Device 40", exact: true }).evaluate((link: HTMLElement) => { link.click() }) // a mouse would scroll to it first
    await expect(page.locator("h1")).toHaveText("Device 40")
    const back = page.getByRole("link", { name: "Back to the devices" })
    await back.click()
    await expect(page.locator(rows).first()).toContainText("Device 25")
    await expect.poll(() => page.evaluate(() => scrollY)).toBe(500)

    // Opened by its address, there is nothing to go back to
    await page.goto("/devices/1040")
    await back.click()
    await expect(page).toHaveURL("/")
    await expect(page.locator(rows).first()).toBeVisible()
})

test("the address has the search and filters, and wins over what the browser remembers", async ({ page, browser }) => {
    await many(page, 9)
    await page.goto("/")
    const show = page.getByRole("group", { name: "Show" })
    await show.getByRole("button", { name: "Offline" }).click()
    await page.getByLabel("Search devices").fill("192.0.2.4")
    await expect(page).toHaveURL("/?show=offline&search=192.0.2.4")
    await expect(page.locator(rows)).toHaveCount(1)
    const shared = page.url()

    // It is no step in the browser's history, and a link to the list keeps it
    await page.getByRole("link", { name: "Labels" }).click()
    await expect(page).toHaveURL("/labels")
    await page.getByRole("link", { name: "Devices", exact: true }).click()
    await expect(page).toHaveURL(shared)

    // The browser's Back restores what was filtered then
    await page.getByRole("banner").getByRole("button", { name: "2 new" }).click()
    await expect(page).toHaveURL("/?show=new")
    await expect(page.locator(rows)).toHaveCount(2)
    await page.goBack()
    await expect(page).toHaveURL(shared)
    await expect(page.getByLabel("Search devices")).toHaveValue("192.0.2.4")
    await expect(page.locator(rows)).toHaveCount(1)

    const other = await (await browser.newContext()).newPage()
    await many(other, 9)
    await other.goto("/")
    await other.getByRole("group", { name: "Show" }).getByRole("button", { name: "New" }).click()
    await other.goto(shared)
    await expect(other.locator(rows)).toHaveCount(1)
    await expect(other.getByRole("group", { name: "Show" }).getByRole("button", { name: "Offline" })).toHaveAttribute("aria-pressed", "true")
    await other.goto("/")
    await expect(other).toHaveURL("/?show=new")
    await other.context().close()
})

test("the tiles do the same as the tabs", async ({ page }) => {
    await many(page, 9)
    await page.goto("/")
    const tiles = page.getByRole("group", { name: "Totals" })
    for (const [name, found] of [["Offline", 3], ["Online", 6], ["New", 2], ["Total", 9]] as const) {
        const tile = tiles.getByRole("button", { name })
        await expect(tile).toContainText(String(found))
        await tile.click()
        await expect(page.locator(rows)).toHaveCount(found)
        await expect(page.getByRole("group", { name: "Show" }).getByRole("button", { name: name === "Total" ? "All" : name })).toHaveAttribute("aria-pressed", "true")
    }
})

test("searching moves nothing below it", async ({ page }) => {
    await fillLabels(page)
    await page.goto("/")
    const top = async (): Promise<number | undefined> => (await page.locator(".table").boundingBox())?.y
    for (const width of [1000, 1100, 1200, 1250, 1280, 1330, 1400, 1920]) {
        await page.setViewportSize({ width, height: 800 })
        await page.getByLabel("Search devices").fill("")
        const before = await top()
        await page.getByLabel("Search devices").fill("nothing")
        await expect(page.getByRole("button", { name: "Clear filters" })).toBeVisible()
        expect(await top(), String(width)).toBe(before)
        await expect(page.getByRole("button", { name: "Add device" })).toBeInViewport({ ratio: 1 })
    }
})

test("the IP and MAC of a device can be copied", async ({ page, request, context }) => {
    // The test's address has no https, so this is the older way. Pasting shows what it copied
    const device = (await devices(request)).find(one => one.ip === process.env["WIFI_IP"])
    await page.goto(`/devices/${String(device?.id)}`)
    for (const [what, text] of [["IP address", device?.ip ?? "?"], ["MAC address", (device?.macs[0]?.mac ?? "?").toUpperCase()]] as const) {
        const button = page.getByRole("button", { name: `Copy ${what}` })
        await button.click()
        await expect(button).toHaveClass(/copied/)
        await expect(button).toBeFocused()
        await expect(page.locator(".facts").getByRole("status").filter({ hasText: "Copied" }).first()).toBeAttached()
        const other = await context.newPage()
        await other.goto("/")
        await other.getByLabel("Search devices").focus()
        await other.keyboard.press("ControlOrMeta+V")
        await expect(other.getByLabel("Search devices")).toHaveValue(text)
        await other.close()
    }
})

test("a scan says what it found, also on a phone", async ({ page }) => {
    for (const width of [1280, 320]) {
        await page.setViewportSize({ width, height: 640 })
        await page.goto("/")
        const bar = async (): Promise<number | undefined> => (await page.locator(".top-bar").boundingBox())?.height
        const before = await bar()
        await page.getByRole("button", { name: "Scan now" }).click()
        await expect(page.locator(".scan-result")).toHaveText(/^\d+ devices? answered, (none|\d+) new$/, { timeout: 20_000 })
        await expect(page.locator(".scan-result")).toBeInViewport({ ratio: 1 })
        expect(await bar()).toBe(before)
        expect(await sidewaysScroll(page)).toBe(0)
    }
})

test("a phone's list shows the status, and a device's boxes are no higher than they need", async ({ page }) => {
    await many(page, 3, { dnsName: "a.lan" })
    await page.goto("/")
    const dots = page.locator(`${rows} .status-dot`)
    await expect(dots.first()).toBeHidden()
    await page.setViewportSize({ width: 390, height: 800 })
    await expect(dots.first()).toBeInViewport({ ratio: 1 })
    expect(await dots.evaluateAll(all => all.map(dot => dot.getAttribute("aria-label")))).toEqual(["Offline", "Online", "Online"])
    await page.getByRole("link", { name: "Device 1", exact: true }).click()
    const heights = await page.locator(".facts > div").evaluateAll(all => all.map(one => one.getBoundingClientRect().height))
    expect(heights[1]).toBeLessThan(heights[0] ?? 0)
})

test("each page has its name in the browser's title", async ({ page }) => {
    for (const [path, title] of [["/labels", "Labels · Tom & Jerry"], ["/settings", "Settings · Tom & Jerry"], ["/api-docs", "API · Tom & Jerry"]] as const) {
        await page.goto(path)
        await expect(page).toHaveTitle(title)
    }
    await page.getByRole("link", { name: "Devices" }).click()
    await expect(page).toHaveTitle(/^Tom & Jerry/)
})
