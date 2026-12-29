// The sidebar's width, and how it collapses, in a real browser.
import { expect, test, type Locator } from "@playwright/test"
import { watchForProblems } from "./app"

watchForProblems()

test("the sidebar can be made wider and narrower, and stays so", async ({ page }) => {
    const width = async (): Promise<number | undefined> => (await page.locator("#sidebar").boundingBox())?.width
    const drag = async (from: number, to: number): Promise<void> => {
        await page.mouse.move(from, 300)
        await page.mouse.down()
        await page.mouse.move(to, 320, { steps: 4 })
        await page.mouse.up()
    }
    await page.goto("/")
    await expect.poll(width).toBe(180)
    // Everything fits, also with a newer version
    expect(await page.locator("#sidebar").evaluate(bar => bar.scrollWidth - bar.clientWidth)).toBe(0)
    expect(await page.locator(".version").evaluate(line => line.scrollWidth - line.clientWidth)).toBe(0)
    await drag(180, 300)
    await expect.poll(width).toBe(300)
    await page.reload()
    await expect.poll(width).toBe(300)
    await drag(300, 20)
    await expect.poll(width).toBe(180)
    const splitter = page.getByRole("separator", { name: "Sidebar width" })
    await splitter.focus()
    await page.keyboard.press("ArrowRight")
    await expect.poll(width).toBe(196)
    await splitter.dblclick({ position: { x: 5, y: 100 } }) // the middle has the tab that collapses it
    await expect.poll(width).toBe(180)
    await page.setViewportSize({ width: 390, height: 640 })
    await expect(splitter).toBeHidden()
})

test("the sidebar collapses to its icons, and stays so", async ({ page }) => {
    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        await route.fulfill({ json: { ...await response.json() as object, newerVersion: "99.0.0" } })
    })
    const sidebar = page.locator("#sidebar")
    const width = async (): Promise<number | undefined> => (await sidebar.boundingBox())?.width
    const turned = async (): Promise<string> => await page.locator(".collapse-button .icon").evaluate(icon => getComputedStyle(icon).rotate)
    await page.goto("/")
    const collapse = page.getByRole("button", { name: "Collapse the sidebar" })
    const expand = page.getByRole("button", { name: "Expand the sidebar" })
    // On its edge, and collapsing it moves nothing up or down
    const heights = async (): Promise<unknown[]> => await sidebar.locator(".brand, .network, progress, .links a, .version .logo")
        .evaluateAll(parts => parts.map(part => [part.getBoundingClientRect().top, part.getBoundingClientRect().height]))
    const before = await heights()
    // Also while its width changes, when the words are wider than it: no scrollbar below them (the browser of the tests hides those)
    await expect(sidebar).toHaveCSS("overflow-x", "hidden")
    expect((await collapse.boundingBox())?.x).toBe(179)
    await collapse.click()
    await expect.poll(width).toBe(64)
    await expect.poll(turned).toBe("-180deg") // from 0, which is anticlockwise
    expect((await expand.boundingBox())?.x).toBe(63)
    expect(await heights()).toEqual(before)
    await page.reload()
    await expect.poll(width).toBe(64)
    await expect(page.getByRole("separator", { name: "Sidebar width" })).toHaveCount(0)
    expect(await sidebar.evaluate(bar => bar.scrollWidth - bar.clientWidth)).toBe(0)
    const box = async (part: Locator): Promise<DOMRect> => part.evaluate(element => element.getBoundingClientRect().toJSON() as DOMRect)
    const update = await box(page.getByRole("link", { name: "Update available: v99.0.0" }))
    const logo = await box(sidebar.locator(".version .logo"))
    const api = await box(sidebar.getByRole("link", { name: "API" }))
    expect(update.left).toBeGreaterThan(logo.right)
    expect(update.right).toBeLessThan(64)
    expect(logo.top - api.bottom).toBeGreaterThan(0)
    expect(logo.top - api.bottom).toBeLessThan(20) // just above the version
    // The links keep their names
    await page.getByRole("navigation").getByRole("link", { name: "Labels" }).click()
    await expect(page).toHaveURL("/labels")

    // A phone's menu has the words all the same
    await page.setViewportSize({ width: 390, height: 640 })
    await page.getByRole("button", { name: "Menu" }).click()
    await expect.poll(width).toBe(260)
    await expect(expand).toBeHidden()
    expect((await sidebar.getByText("Labels").boundingBox())?.width).toBeGreaterThan(20)

    await page.setViewportSize({ width: 1280, height: 800 })
    await expand.click()
    await expect.poll(width).toBe(180)
    await expect.poll(turned).toMatch(/^(none|0deg)$/)
})
