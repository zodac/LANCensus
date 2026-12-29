// The panel of an inventory, with answers as if there were a Homebox. The Go tests have the real ones.
import { expect, test, type Locator, type Page } from "@playwright/test"
import { devices, pretendToBe, problems, watchForProblems } from "./app"

watchForProblems()

const pixel = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64")
const item = {
    name: "NAS", values: [{ key: "notes", name: "Notes", value: "One\n<b>two</b>", currency: "" }, { key: "purchasePrice", name: "Purchase price", value: "1299.5", currency: "NZD" },
        { key: "custom:Website", name: "Website", value: "https://example.com/disks", currency: "" }, { key: "custom:Shop", name: "Shop", value: "[Shop](javascript:alert(1))", currency: "" },
        { key: "description", name: "Description", value: "A box of disks", currency: "" }], link: "http://homebox.example/item/1", fetchedAt: new Date().toISOString(), problem: "",
    photos: [{ id: "a", title: "front.png", thumbnail: true, original: true, primary: true }, { id: "b", title: "back.heic", thumbnail: true, original: false, primary: false }],
    documents: [{ id: "c", title: "shop.pdf", type: "receipt", link: "http://homebox.example/api/v1/entities/1/attachments/c" }],
}

async function withInventory(page: Page, linked: boolean, theItem = item): Promise<string[]> {
    const asked: string[] = []
    let shown = linked ? theItem : null
    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...await response.json() as object, inventory: { id: "homebox", name: "Homebox" } } })
    })
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: (await response.json() as object[]).map(device => ({ ...device, inventory: shown === null ? "" : "homebox", inventoryItem: shown === null ? null : { name: shown.name, link: shown.link } })) })
    })
    await page.route("**/api/inventory/items?**", async route => {
        await route.fulfill({ json: [{ id: "1", name: "NAS", location: "Rack" }] })
    })
    await page.route(/\/inventory(\/refresh)?$/, async route => {
        const method = route.request().method()
        asked.push(method)
        if (method === "DELETE") {
            shown = null
            await route.fulfill({ status: 204 })
            return
        }
        shown = method === "PUT" ? item : shown
        await route.fulfill({ json: { item: shown } })
    })
    await page.route("**/inventory/photos/**", async route => {
        asked.push(route.request().url().replace(/.*photos/, ""))
        await route.fulfill({ contentType: "image/png", body: pixel })
    })
    return asked
}

async function openDevice(page: Page): Promise<void> {
    const [first] = await devices(page.request)
    await page.goto(`/devices/${String(first?.id)}`)
}

test("a device can be linked to an item in Homebox, and unlinked", async ({ page }) => {
    const asked = await withInventory(page, false)
    await openDevice(page)
    const panel = page.locator(".inventory")
    const notes = page.getByRole("heading", { name: "Notes" })
    await expect(notes).toBeVisible()
    await expect(panel.getByRole("heading", { name: "Homebox" })).toBeVisible()
    await panel.getByRole("button", { name: "Link to an item…" }).click()
    expect(asked).toEqual([]) // the list of devices says already that it has none
    await expect(page.getByRole("dialog", { name: "Link to an item in Homebox" })).toBeVisible()
    const link = page.getByRole("dialog").getByRole("button", { name: "Link" })
    await expect(link).toBeDisabled()
    await page.getByRole("radio", { name: "NAS Rack" }).check()
    await link.click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(panel.locator("dd")).toHaveText(["A box of disks", "One\n<b>two</b>", "$1,299.50", "[Shop](javascript:alert(1))"])
    const links = panel.getByRole("list", { name: "Links" }).getByRole("link")
    await expect(links).toHaveText(["Website"])
    await expect(links).toHaveAttribute("href", "https://example.com/disks")
    await expect(notes).toHaveCount(0)
    await expect(panel.getByRole("link", { name: "shop.pdf" })).toHaveAttribute("href", item.documents[0]?.link ?? "")
    await panel.getByRole("button", { name: "Refresh" }).click()
    await expect(panel.getByText("Refreshed")).toBeVisible()
    await panel.getByRole("button", { name: "Unlink" }).click()
    await expect(panel.getByRole("button", { name: "Link to an item…" })).toBeVisible()
    await expect(notes).toBeVisible()
})

test("a search that fails says why, and doesn't look as if it still searches", async ({ page }) => {
    await withInventory(page, false)
    await page.route("**/api/inventory/items?**", async route => {
        await route.fulfill({ status: 424, json: { error: "Homebox is unavailable" } })
    })
    await openDevice(page)
    await page.locator(".inventory").getByRole("button", { name: "Link to an item…" }).click()
    const dialog = page.getByRole("dialog")
    await expect(dialog.getByText("Homebox is unavailable")).toBeVisible()
    await expect(dialog.getByText("Searching…")).toHaveCount(0)
    problems.length = 0 // the browser reports the failed request
})

test("the panel can be collapsed, which the browser remembers", async ({ page }) => {
    await withInventory(page, true)
    await openDevice(page)
    const link = page.locator(".inventory").getByRole("link", { name: "NAS" })
    await expect(link).toBeVisible()
    await page.locator(".inventory summary").click()
    await expect(link).toBeHidden()
    await page.reload()
    await expect(page.locator(".inventory summary")).toBeVisible()
    await expect(link).toBeHidden()
    await page.locator(".inventory summary").press("Enter")
    await expect(link).toBeVisible()
})

test("the panel opens and closes with a short animation, unless the browser asks for none", async ({ page }) => {
    await withInventory(page, true)
    await openDevice(page)
    const section = page.locator(".inventory details")
    await expect(section.getByRole("link", { name: "NAS" })).toBeVisible()
    await expect(section.getByRole("button", { name: "Refresh" })).toBeVisible()
    // Without the page's own animation, which makes everything a little smaller at first
    const heightOf = async (place: Locator): Promise<number> => place.evaluate((element: HTMLElement) => element.offsetHeight)
    const full = await heightOf(section)
    const closed = await heightOf(section.locator("summary"))
    // The section's height in each frame after a click
    const heights = async (): Promise<number[]> => section.evaluate(async (element: HTMLElement) => {
        element.querySelector("summary")?.click()
        const seen: number[] = []
        for (const start = performance.now(); performance.now() < start + 500;) {
            await new Promise(requestAnimationFrame)
            seen.push(element.offsetHeight)
        }
        return seen
    })
    for (const [reducedMotion, moves] of [["no-preference", true], ["reduce", false]] as const) {
        await page.emulateMedia({ reducedMotion })
        for (const end of [closed, full]) {
            const seen = await heights()
            expect(Math.abs((seen.at(-1) ?? -1) - end)).toBeLessThanOrEqual(1) // rounded
            expect(seen.some(height => height > closed + 1 && height < full - 1)).toBe(moves)
        }
    }
})

test("a phone shows everything too", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 })
    await withInventory(page, true)
    await openDevice(page)
    const panel = page.locator(".inventory")
    await expect(panel.getByText("A box of disks")).toBeVisible()
    await expect(panel.getByRole("link", { name: "Website" })).toBeVisible()
    await expect(panel.getByRole("link", { name: "shop.pdf" })).toBeVisible()
})

test("the photos of an item open in a gallery", async ({ page }) => {
    const asked = await withInventory(page, true)
    await openDevice(page)
    await page.getByRole("button", { name: "Show front.png" }).click()
    const dialog = page.getByRole("dialog")
    await expect(dialog.getByRole("img", { name: "front.png" })).toBeVisible()
    await expect(dialog).toContainText("1 of 2")
    await expect(dialog).toContainText("front.png(Primary photo)")
    const ring = dialog.locator("button:focus-visible")
    await page.keyboard.press("ArrowRight")
    await expect(dialog.getByRole("img", { name: "back.heic" })).toBeVisible()
    await expect(ring).toHaveCount(0)
    await expect(dialog).not.toContainText("Primary")
    await dialog.getByRole("button", { name: "Next photo" }).click()
    await expect(dialog).toContainText("1 of 2")
    await page.keyboard.press("ArrowLeft")
    await expect(dialog).toContainText("2 of 2")
    await expect(ring).toHaveCount(0)
    await page.keyboard.press("ArrowLeft")
    await dialog.getByRole("button", { name: "Close" }).click()
    await expect(dialog).toHaveCount(0)
    expect(new Set(asked)).toEqual(new Set(["GET", "/a", "/a/thumbnail", "/b/thumbnail"])) // no browser shows the original of the second
})

test("long texts are cut short, with a tooltip", async ({ page }) => {
    const long = "x".repeat(400)
    await page.setViewportSize({ width: 390, height: 800 })
    await withInventory(page, true, {
        ...item, name: long, photos: item.photos.map(photo => ({ ...photo, title: long })), documents: item.documents.map(found => ({ ...found, title: long })),
        values: [{ key: "description", name: "Description", value: long, currency: "" }, { key: "assetId", name: "Asset ID", value: long, currency: "" }],
    })
    await openDevice(page)
    const values = page.locator(".inventory dd")
    await expect(values).toHaveText([`${"x".repeat(255)}…`, `${"x".repeat(64)}…`])
    await values.last().locator("span").hover()
    await expect(page.getByText(long, { exact: true }).last()).toBeVisible()
    const tooWide = async (): Promise<boolean> => page.evaluate(() => document.documentElement.scrollWidth > innerWidth)
    expect(await tooWide()).toBe(false)
    await page.locator(".photos button").first().click()
    const dialog = page.getByRole("dialog")
    await expect(dialog.getByText("(Primary photo)")).toBeInViewport({ ratio: 1 })
    await expect(dialog.getByText("1 of 2")).toBeInViewport({ ratio: 1 })
    await expect(dialog.getByRole("button", { name: "Close" })).toBeInViewport({ ratio: 1 })
    expect(await dialog.evaluate(element => element.scrollWidth > element.clientWidth)).toBe(false)
})

test("a photo that can't be read says so", async ({ page }) => {
    await withInventory(page, true)
    await page.route("**/inventory/photos/a**", async route => { await route.fulfill({ contentType: "image/png", body: "not a picture" }) })
    await openDevice(page)
    const photo = page.getByRole("button", { name: "Show front.png" })
    await expect(photo).toHaveText("Unavailable")
    await photo.click()
    await expect(page.getByRole("dialog")).toContainText("Unavailable")
    await page.keyboard.press("ArrowRight")
    await expect(page.getByRole("dialog").getByRole("img", { name: "back.heic" })).toBeVisible()
})

test("the fields can be chosen and put in order", async ({ page }) => {
    await withInventory(page, true)
    let sent: unknown
    await page.route("**/api/inventory/fields", async route => {
        if (route.request().method() === "PATCH") {
            sent = route.request().postDataJSON()
            await route.fulfill({ status: 204 })
            return
        }
        const available = [{ key: "description", name: "Description" }, { key: "location", name: "Location" }, { key: "tags", name: "Tags" }, { key: "notes", name: "Notes" }]
        await route.fulfill({ json: { available, fields: ["notes", "location"], problem: "" } })
    })
    await page.goto("/settings")
    const rows = page.getByRole("list", { name: "Fields to show" }).getByRole("listitem")
    const fields = page.locator("summary", { hasText: "Fields" })
    await expect(fields).toHaveText("Fields2 of 4")
    await expect(rows).toHaveCount(0) // until it is open
    await fields.click()
    await expect(rows).toHaveText(["Notes", "Location", "Description", "Tags"])
    await page.getByRole("checkbox", { name: "Tags" }).check()
    await expect(page.getByRole("checkbox", { name: "Tags" })).toBeFocused()
    const up = page.getByRole("button", { name: "Move Tags up" })
    await up.click()
    await expect(up).toBeFocused()
    await up.press("Enter")
    await expect(rows).toHaveText(["Tags", "Notes", "Location", "Description"])
    await expect(up).toHaveAttribute("aria-disabled", "true")
    await page.getByRole("checkbox", { name: "Notes" }).uncheck()
    await expect(rows).toHaveText(["Tags", "Location", "Description", "Notes"])
    await page.getByRole("checkbox", { name: "Description" }).check() // is always the first
    await expect(rows).toHaveText(["Description", "Tags", "Location", "Notes"])
    await expect(page.getByRole("button", { name: /Move Description/ })).toHaveCount(0)
    await expect(up).toHaveAttribute("aria-disabled", "true")
    await page.locator("form").filter({ has: rows }).getByRole("button", { name: "Save" }).click()
    await expect.poll(() => sent).toEqual({ fields: ["description", "tags", "location"] })
})

test("very many fields scroll in a box of their own", async ({ page }) => {
    await withInventory(page, true)
    const available = Array.from({ length: 500 }, (_, index) => ({ key: `custom:${String(index)}`, name: `Field ${String(index)}` }))
    await page.route("**/api/inventory/fields", async route => {
        await route.fulfill({ json: { available, fields: ["custom:0"], problem: "Homebox is unavailable, so some custom fields may be out of date" } })
    })
    for (const width of [1280, 390]) {
        await page.setViewportSize({ width, height: 800 })
        await page.goto("/settings")
        await expect(page.getByText("so some custom fields may be out of date")).toBeVisible()
        await page.locator("summary", { hasText: "Fields" }).click()
        const list = page.getByRole("list", { name: "Fields to show" })
        await expect.poll(async () => list.evaluate((box: HTMLElement) => box.offsetHeight)).toBe(480)
        expect(await list.evaluate(box => box.scrollWidth > box.clientWidth)).toBe(false)
        const last = page.getByRole("checkbox", { name: "Field 499" })
        await last.check()
        await expect(last).toBeFocused()
        await expect(last).toBeInViewport() // though it moved up to the others that are chosen
        await expect(page.locator("form").filter({ has: list }).getByRole("button", { name: "Save" })).toBeEnabled()
    }
})

test("a viewer sees an item, but can't change the link", async ({ page }) => {
    await pretendToBe(page, { name: "Zoë", role: "viewer" })
    await withInventory(page, true)
    await openDevice(page)
    const panel = page.locator(".inventory")
    await expect(panel.getByRole("link", { name: "NAS" })).toBeVisible()
    await expect(panel.getByRole("button", { name: /Refresh|Unlink/ })).toHaveCount(0)
})

test("a column of the list links to each device's item, once a device has one", async ({ page }) => {
    const header = page.locator("th.column").filter({ hasText: "Inventory" })
    const choice = page.getByRole("group", { name: "Columns" }).getByLabel("Inventory", { exact: true })
    await page.goto("/")
    await page.getByRole("button", { name: "Columns" }).click()
    await expect(page.getByRole("group", { name: "Columns" }).getByLabel("Vendor", { exact: true })).toBeVisible()
    await expect(choice).toHaveCount(0) // there is no tool
    await withInventory(page, false)
    await page.reload()
    await expect(page.locator("th.column").first()).toBeVisible()
    await expect(header).toHaveCount(0)
    await page.getByRole("button", { name: "Columns" }).click()
    await expect(choice).not.toBeChecked()

    const names = ["NAS", "", `${"Very long ".repeat(20)}name`]
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const found = await response.json() as object[]
        await route.fulfill({ response, json: found.map((device, index) => {
            const name = names[index]
            return { ...device, inventory: name === undefined ? "" : "homebox", inventoryItem: name === undefined ? null : { name, link: `http://homebox.example/item/${String(index)}` } }
        }) })
    })
    await page.reload()
    await expect(header).toHaveCount(1)
    const cells = page.locator("tbody:not(.hidden-row) td.inventory")
    const link = cells.getByRole("link", { name: "NAS" })
    await expect(link).toHaveAttribute("href", "http://homebox.example/item/0")
    await expect(link).toHaveAttribute("target", "_blank")
    await expect(cells.getByRole("link", { name: "Open in Homebox" })).toHaveAttribute("href", "http://homebox.example/item/1") // never read
    const long = cells.getByRole("link", { name: /^Very long/ })
    if (await long.count() > 0) {
        expect((await long.boundingBox())?.height).toBeLessThan(30)
    }
    // Those without an item come last
    await header.getByRole("button").click()
    await expect(cells.first()).toHaveText("NAS")
})

test("without an inventory there is no panel", async ({ page }) => {
    await openDevice(page)
    await expect(page.locator(".device-page")).toBeVisible()
    await expect(page.locator(".inventory")).toHaveCount(0)
})

test("an item of another tool than the one that is set up doesn't count", async ({ page }) => {
    await withInventory(page, false)
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: (await response.json() as object[]).map(device => ({ ...device, inventory: "other" })) })
    })
    await openDevice(page)
    await expect(page.getByRole("heading", { name: "Notes" })).toBeVisible()
    await expect(page.locator(".inventory").getByRole("button", { name: "Link to an item…" })).toBeVisible()
})
