// The interface in a phone's small window, and with a finger.
import { expect, test } from "@playwright/test"
import { fillLabels, pick, sidewaysScroll, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

test("a phone never scrolls sideways, and has a menu", async ({ page, request }) => {
    const long = "A-very-long-name-without-any-space-".repeat(5)
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:03", name: long } })).json() as FoundDevice
    await page.setViewportSize({ width: 320, height: 640 })
    for (const path of ["/", `/devices/${String(added.id)}`, "/labels", "/settings"]) {
        await page.goto(path)
        await expect(page.locator("main .panel").first()).toBeVisible()
        expect(await sidewaysScroll(page), path).toBe(0)
    }
    // Nor do the buttons squeeze a device's name
    await page.goto(`/devices/${String(added.id)}`)
    for (const width of [320, 390, 480]) {
        await page.setViewportSize({ width, height: 640 })
        expect((await page.locator(".device-header .grow").boundingBox())?.width, String(width)).toBeGreaterThan(140)
    }
    await page.getByRole("button", { name: "Edit name" }).click()
    for (const width of [320, 390, 480]) {
        await page.setViewportSize({ width, height: 640 })
        expect(await sidewaysScroll(page), String(width)).toBe(0)
    }
    await page.setViewportSize({ width: 320, height: 640 })

    const link = page.getByRole("link", { name: "Labels" })
    await expect(link).toBeHidden()
    const button = page.getByRole("button", { name: "Menu" })
    const turned = async (): Promise<string> => await button.locator(".icon").evaluate(icon => getComputedStyle(icon).rotate)
    // The browser would draw its own highlight over what is tapped
    expect(await page.locator("body *").evaluateAll(all => all.filter(one =>
        getComputedStyle(one).getPropertyValue("-webkit-tap-highlight-color") !== "rgba(0, 0, 0, 0)").map(one => one.outerHTML))).toEqual([])
    expect(await turned()).toBe("none")
    await button.click()
    await expect(link).toBeVisible()
    await expect.poll(turned).toBe("90deg")
    // It stays above the open menu, beside the logo, and closes it again
    const logo = await page.getByRole("navigation").locator("img").boundingBox()
    const box = await button.boundingBox()
    expect(logo?.x).toBeGreaterThan((box?.x ?? 0) + (box?.width ?? 0))
    await button.click()
    await expect(link).toBeHidden()
    await expect.poll(turned).toMatch(/^(none|0deg)$/)
    await button.click()
    await link.click()
    await expect(page.locator("h1")).toHaveText("Labels")
    await expect(link).toBeHidden()
})

test("a phone hides the search and menus behind a button, and has every column", async ({ page }) => {
    await fillLabels(page)
    await page.setViewportSize({ width: 390, height: 800 })
    await page.goto("/")
    const filter = page.getByRole("button", { name: /^Filter/ })
    const searchBox = page.getByLabel("Search devices")
    await expect(searchBox).toBeHidden()
    await expect(page.getByRole("button", { name: /^Device type: / })).toBeHidden()
    await filter.click()
    await searchBox.fill(process.env["WIFI_IP"] ?? "?")
    await pick(page, "Device type", "No device type")
    await filter.click()
    await expect(searchBox).toBeHidden()
    await expect(filter).toHaveAccessibleName("Filter, 2 in use")
    // Every button is on one line, for which the narrowest have only the filter's icon
    for (const width of [320, 360, 380, 381, 390]) {
        await page.setViewportSize({ width, height: 800 })
        expect((await page.locator(".controls").boundingBox())?.height, String(width)).toBeLessThan(45)
        await expect(filter.getByText("Filter")).toBeVisible({ visible: width > 380 })
        await expect(filter.locator(".icon")).toBeVisible()
        await expect(filter.getByText("2")).toBeVisible()
    }
    await expect(page.getByRole("button", { name: "Add device" })).toBeInViewport({ ratio: 1 })
    await expect(page.locator("tbody tr:visible")).toHaveCount(1)

    // The table scrolls to its last column, and the menu for the columns stays in place
    await expect(page.locator("th.column")).toHaveCount(9)
    const button = page.getByRole("button", { name: "Columns" })
    await expect(button).toBeInViewport({ ratio: 1 })
    const before = await button.boundingBox()
    await expect(page.locator("tbody tr:visible td.uptime")).not.toBeInViewport()
    await page.locator(".table").evaluate(table => { table.scrollLeft = table.scrollWidth })
    await expect(page.locator("tbody tr:visible td.uptime")).toBeInViewport({ ratio: 1 })
    expect(await button.boundingBox()).toEqual(before)
    // The open sidebar's backdrop covers the table's header too
    await page.getByRole("button", { name: "Menu" }).click()
    await expect(page.locator(".backdrop")).toBeVisible()
    expect(await button.evaluate(covered => {
        const { x, y, width, height } = covered.getBoundingClientRect()
        return document.elementFromPoint(x + width / 2, y + height / 2)?.className
    })).toBe("backdrop")
    await page.getByRole("button", { name: "Menu" }).click()
    await button.click()
    const menu = page.getByRole("group", { name: "Columns" })
    await expect(menu).toBeInViewport({ ratio: 1 })
    await menu.getByLabel("Owner", { exact: true }).uncheck()
    await expect(page.locator("th.column")).toHaveCount(8)
    expect(await sidewaysScroll(page)).toBe(0)

    await page.setViewportSize({ width: 1280, height: 800 })
    await expect(filter).toBeHidden()
    await expect(searchBox).toBeVisible()
})

test("a finger on the table's header scrolls it", async ({ browser }) => {
    const context = await browser.newContext({ baseURL: process.env["APP_ADDRESS"], viewport: { width: 390, height: 800 }, hasTouch: true, isMobile: true })
    const page = await context.newPage()
    await page.goto("/")
    await page.locator("tbody tr").first().waitFor()
    const header = await page.locator("thead tr").boundingBox()
    const y = (header?.y ?? 0) + (header?.height ?? 0) / 2
    const session = await context.newCDPSession(page)
    await session.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x: 250, y }] })
    for (let x = 240; x >= 100; x -= 10) {
        await session.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: [{ x, y }] })
    }
    await session.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] })
    await expect.poll(() => page.locator(".table").evaluate(table => table.scrollLeft)).toBeGreaterThan(50)
    await expect(page.locator("th.column").first()).toContainText("Device")
    await context.close()
})
