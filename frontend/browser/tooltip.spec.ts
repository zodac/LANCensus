// The app's tooltip, which has the whole of every text that is cut short.
import { expect, test, type APIRequestContext, type Locator, type Page } from "@playwright/test"
import { opened, watchForProblems, type FoundDevice, pretendToBe } from "./app"

watchForProblems()

const long = "A name that is much too long for the place that it has".repeat(2)
const made: string[] = []
let device = 0

async function create(request: APIRequestContext, path: string, data: object): Promise<number> {
    const { id } = await (await request.post(path, { data })).json() as FoundDevice
    made.push(`${path}/${String(id)}`)
    return id
}

test.beforeEach(async ({ request }) => {
    device = await create(request, "/api/devices", { mac: "00:11:22:00:00:C1", name: long })
    await request.patch(`/api/devices/${String(device)}`, {
        data: {
            deviceTypeId: await create(request, "/api/device-types", { name: `Type ${long}`.slice(0, 100), icon: "cpu" }),
            ownerId: await create(request, "/api/owners", { name: `Owner ${long}`.slice(0, 100) }),
            roomId: await create(request, "/api/rooms", { name: `Room ${long}`.slice(0, 100) }),
            vendorName: `Vendor ${long}`,
        },
    })
})

test.afterEach(async ({ request }) => {
    for (const path of made.splice(0)) {
        await request.delete(path)
    }
})

const tooltip = (page: Page): Locator => page.getByRole("tooltip")
const row = (page: Page): Locator => page.locator("tbody:not(.hidden-row) tr").filter({ hasText: "Vendor A name" })

// The texts that are cut short in the page without a way to a tooltip.
async function cutShort(page: Page): Promise<string[]> {
    return await page.locator("main").evaluate(main => {
        const all = [...main.querySelectorAll("*")].filter(one => {
            const { overflowX, textOverflow } = getComputedStyle(one)
            const clips = one instanceof HTMLInputElement || overflowX !== "visible" && textOverflow === "ellipsis"
            return clips && one.closest(".hidden-row") === null && one.scrollWidth > one.clientWidth
        })
        return all.filter(one => !one.closest("[data-tip], [data-cut]")).map(one => one.outerHTML)
    })
}

test("every text that is cut short has a tooltip with all of it", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.goto("/")
    await opened(page)
    expect(await cutShort(page)).toEqual([])
    for (const [column, text] of [["vendor", "Vendor"], ["deviceType", "Type"], ["owner", "Owner"], ["room", "Room"]] as const) {
        await row(page).locator(`td.${column} [data-cut]`).hover()
        await expect(tooltip(page)).toHaveText(new RegExp(`^${text} A name .*`))
        await expect(tooltip(page)).toBeInViewport({ ratio: 1 })
    }
    expect(await tooltip(page).evaluate(box => getComputedStyle(box).fontSize)).toBe("15px")
    await page.keyboard.press("Escape")
    await expect(tooltip(page)).toBeHidden()

    // A menu's choice, and what is typed in the search or asked for there
    await page.getByRole("button", { name: /^Owner: / }).click()
    await page.getByRole("option", { name: /^Owner A name/ }).click()
    await page.keyboard.press("Escape")
    await page.locator(".pick.active [data-cut]").hover()
    await expect(tooltip(page)).toHaveText(/^Owner A name/)
    await page.getByLabel("Search devices").fill(long)
    await page.getByLabel("Search devices").hover()
    await expect(tooltip(page)).toHaveText(long)
})

test("an API key that is shown has a tooltip where a phone cuts it short", async ({ page }) => {
    const key = "FIRSTKEYFIRSTKEYFIRSTKEY22"
    await page.setViewportSize({ width: 390, height: 844 })
    await pretendToBe(page, { name: "Zoë", role: "admin" })
    await page.route("**/api/api-keys", async route => { await route.fulfill({ json: { readOnly: key, readWrite: "" } }) })
    await page.goto("/settings")
    await page.getByRole("button", { name: "Show", exact: true }).click()
    await page.getByLabel("Viewer key", { exact: true }).hover()
    await expect(tooltip(page)).toHaveText(key)
})

test("the sidebar's title, repository and collapse button have no tooltips", async ({ page }) => {
    await page.goto("/")
    for (const one of [page.locator(".brand"), page.locator(".version a").first(), page.getByRole("button", { name: "Collapse the sidebar" })]) {
        await one.hover()
        await page.waitForTimeout(500) // longer than a tooltip takes
        await expect(tooltip(page)).toBeHidden()
    }
})

test("a text that isn't cut short has no tooltip", async ({ page, request }) => {
    await request.patch(`/api/devices/${String(device)}`, { data: { vendorName: "Short" } })
    await page.goto("/")
    await opened(page)
    await page.locator("tbody:not(.hidden-row) td.vendor").getByText("Short", { exact: true }).hover()
    await page.waitForTimeout(500) // longer than a tooltip takes
    await expect(tooltip(page)).toBeHidden()
})

test("a device's page has tooltips for its labels, and for its fields until somebody types", async ({ page }) => {
    await page.setViewportSize({ width: 900, height: 800 })
    await page.goto(`/devices/${String(device)}`)
    await opened(page)
    expect(await cutShort(page)).toEqual([])
    await page.locator(".device-header .pill.label").nth(1).hover()
    await expect(tooltip(page)).toHaveText(/^Owner: Owner A name/)
    await page.getByRole("button", { name: "Edit vendor" }).click()
    const vendor = page.getByRole("textbox", { name: "Vendor" })
    await vendor.hover()
    await expect(tooltip(page)).toHaveText(`Vendor ${long}`)
    await page.mouse.move(0, 0)
    await expect(tooltip(page)).toBeHidden()
    await vendor.press("Escape")
    await page.keyboard.press("Enter") // on the pencil
    await expect(vendor).toBeFocused()
    await expect(tooltip(page)).toHaveText(`Vendor ${long}`)
    await vendor.press("End")
    await vendor.pressSequentially("!")
    await expect(tooltip(page)).toBeHidden()
    expect(await cutShort(page)).toEqual([])
})

test("the keyboard shows a button's tooltip, and an open dialog doesn't cover one", async ({ page }) => {
    await page.goto("/")
    const theme = page.getByRole("button", { name: "Dark mode" })
    await page.getByRole("button", { name: "Scan now" }).focus()
    await page.keyboard.press("Tab")
    await expect(theme).toBeFocused()
    await expect(tooltip(page)).toHaveText(/^Switch to (dark|light) mode$/)
    await expect(theme).toHaveAccessibleDescription(/^Switch to/)
    await page.goto("/labels")
    await page.getByRole("region", { name: "Owners" }).getByRole("button", { name: "Add" }).click()
    await page.getByRole("dialog").locator("label[data-tip]").first().hover()
    await expect(tooltip(page)).toBeVisible()
    await expect(tooltip(page)).toBeInViewport({ ratio: 1 })
})

test.describe("with a finger", () => {
    test.use({ hasTouch: true, viewport: { width: 390, height: 800 } })

    test("a tap on a label filters by it without a tooltip, and elsewhere in the row opens the device", async ({ page }) => {
        await page.goto("/")
        await opened(page)
        await row(page).locator("td.owner .pill").tap()
        await expect(page.getByRole("button", { name: "Filter, 1 in use" })).toBeVisible()
        await expect(tooltip(page)).toBeHidden()
        await expect(page).toHaveURL(/\/\?owner=\d+$/)
        await row(page).locator("td.vendor").tap()
        await expect(tooltip(page)).toBeHidden()
        await expect(page).toHaveURL(/\/devices\/\d+$/)
    })
})
