// The Homebox panel, with answers as if there were a Homebox. The Go tests have the real ones.
import { expect, test, type Page } from "@playwright/test"
import { devices, pretendToBe, watchForProblems } from "./app"

watchForProblems()

const pixel = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64")
const item = {
    name: "NAS", values: [{ key: "notes", name: "Notes", value: "One\n<b>two</b>", currency: "" }, { key: "purchasePrice", name: "Purchase price", value: "1299.5", currency: "NZD" },
        { key: "custom:Website", name: "Website", value: "https://example.com/disks", currency: "" }, { key: "custom:Shop", name: "Shop", value: "[Shop](javascript:alert(1))", currency: "" },
        { key: "description", name: "Description", value: "A box of disks", currency: "" }], link: "http://homebox.example/item/1", fetchedAt: new Date().toISOString(), problem: "",
    photos: [{ id: "a", title: "front.png", thumbnail: true, original: true, primary: true }, { id: "b", title: "back.heic", thumbnail: true, original: false, primary: false }],
    documents: [{ id: "c", title: "shop.pdf", type: "receipt", link: "http://homebox.example/api/v1/entities/1/attachments/c" }],
}

async function withHomebox(page: Page, linked: boolean, theItem = item): Promise<string[]> {
    const asked: string[] = []
    let shown = linked ? theItem : null
    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...await response.json() as object, homebox: true } })
    })
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: (await response.json() as object[]).map(device => ({ ...device, homebox: shown !== null })) })
    })
    await page.route("**/api/homebox/items?**", async route => {
        await route.fulfill({ json: [{ id: "1", name: "NAS", location: "Rack" }] })
    })
    await page.route(/\/homebox(\/refresh)?$/, async route => {
        const method = route.request().method()
        asked.push(method)
        if (method === "DELETE") {
            shown = null
            await route.fulfill({ status: 204 })
            return
        }
        shown = method === "POST" ? item : shown
        await route.fulfill({ json: { item: shown } })
    })
    await page.route("**/homebox/photos/**", async route => {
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
    await withHomebox(page, false)
    await openDevice(page)
    const panel = page.locator(".homebox")
    const notes = page.getByRole("heading", { name: "Notes" })
    await expect(notes).toBeVisible()
    await panel.getByRole("button", { name: "Link to an item…" }).click()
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

test("the panel can be collapsed, which the browser remembers", async ({ page }) => {
    await withHomebox(page, true)
    await openDevice(page)
    const link = page.locator(".homebox").getByRole("link", { name: "NAS" })
    await expect(link).toBeVisible()
    await page.locator(".homebox summary").click()
    await expect(link).toBeHidden()
    await page.reload()
    await expect(page.locator(".homebox summary")).toBeVisible()
    await expect(link).toBeHidden()
    await page.locator(".homebox summary").press("Enter")
    await expect(link).toBeVisible()
})

test("a phone shows everything too", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 })
    await withHomebox(page, true)
    await openDevice(page)
    const panel = page.locator(".homebox")
    await expect(panel.getByText("A box of disks")).toBeVisible()
    await expect(panel.getByRole("link", { name: "Website" })).toBeVisible()
    await expect(panel.getByRole("link", { name: "shop.pdf" })).toBeVisible()
})

test("the photos of an item open in a gallery", async ({ page }) => {
    const asked = await withHomebox(page, true)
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
    await withHomebox(page, true, {
        ...item, name: long, photos: item.photos.map(photo => ({ ...photo, title: long })), documents: item.documents.map(found => ({ ...found, title: long })),
        values: [{ key: "description", name: "Description", value: long, currency: "" }, { key: "assetId", name: "Asset ID", value: long, currency: "" }],
    })
    await openDevice(page)
    const values = page.locator(".homebox dd")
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
    await withHomebox(page, true)
    await page.route("**/homebox/photos/a**", async route => { await route.fulfill({ contentType: "image/png", body: "not a picture" }) })
    await openDevice(page)
    const photo = page.getByRole("button", { name: "Show front.png" })
    await expect(photo).toHaveText("Unavailable")
    await photo.click()
    await expect(page.getByRole("dialog")).toContainText("Unavailable")
    await page.keyboard.press("ArrowRight")
    await expect(page.getByRole("dialog").getByRole("img", { name: "back.heic" })).toBeVisible()
})

test("the fields can be chosen and put in order", async ({ page }) => {
    await withHomebox(page, true)
    let sent: unknown
    await page.route("**/api/homebox", async route => {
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

test("a viewer sees an item, but can't change the link", async ({ page }) => {
    await pretendToBe(page, { name: "Zoë", role: "viewer" })
    await withHomebox(page, true)
    await openDevice(page)
    const panel = page.locator(".homebox")
    await expect(panel.getByRole("link", { name: "NAS" })).toBeVisible()
    await expect(panel.getByRole("button", { name: /Refresh|Unlink/ })).toHaveCount(0)
})

test("without Homebox there is no panel", async ({ page }) => {
    await openDevice(page)
    await expect(page.locator(".device-page")).toBeVisible()
    await expect(page.locator(".homebox")).toHaveCount(0)
})
