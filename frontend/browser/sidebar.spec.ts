// The sidebar's width, and how it collapses, in a real browser.
import { expect, test, type Locator, type Page } from "@playwright/test"
import { watchForProblems } from "./app"

watchForProblems()

// Before the app reads it, which is once the page is parsed
async function openWith(page: Page, title: string): Promise<void> {
    await page.addInitScript(text => {
        document.addEventListener("readystatechange", () => {
            if (document.readyState === "interactive") {
                document.title = text
            }
        })
    }, title)
    await page.goto("/")
    await expect(page.locator(".brand")).toHaveText(title)
}

const widthOf = async (page: Page): Promise<number> => (await page.locator("#sidebar").boundingBox())?.width ?? 0
// How much of its longest row is cut off
const cut = async (page: Page): Promise<number> => await page.locator("#sidebar").evaluate(bar =>
    Math.max(...[bar, ...bar.querySelectorAll(".word, .version")].map(part => part.scrollWidth - part.clientWidth)))

test("the sidebar is as wide as its longest row, which a title can be", async ({ page }) => {
    await openWith(page, "A")
    await expect(page.locator(".version")).toContainText(" v")
    // Without a long title that is the version
    const room = async (): Promise<number> => await page.locator(".version").evaluate(line =>
        line.getBoundingClientRect().right - (line.firstElementChild?.getBoundingClientRect().right ?? 0))
    await expect.poll(async () => Math.floor(await room())).toBe(16)
    expect(await cut(page)).toBe(0)
    const narrowest = await widthOf(page)
    expect(narrowest).toBeLessThan(180)
    await page.reload()
    expect(await widthOf(page)).toBe(narrowest) // at once

    await openWith(page, "The Smiths' Home Network")
    await expect.poll(async () => await widthOf(page)).toBeGreaterThan(200)
    await expect.poll(async () => await cut(page)).toBe(0)
    expect(await widthOf(page)).toBeLessThan(400)

    await openWith(page, "A very long title ".repeat(10).trim())
    await expect.poll(async () => await widthOf(page)).toBe(400)
    expect(await cut(page)).toBeGreaterThan(0)
})

test("the title has a tooltip only while it is cut short, as zooming in can do", async ({ page }) => {
    const title = "The Smiths' Quite Long Home Network"
    const tooltip = page.getByRole("tooltip")
    await page.setViewportSize({ width: 1280, height: 800 })
    await openWith(page, title)
    await expect.poll(async () => await cut(page)).toBe(0)
    await page.locator(".brand").hover()
    await page.waitForTimeout(500) // longer than a tooltip takes
    await expect(tooltip).toBeHidden()
    await page.mouse.move(600, 400)

    await page.setViewportSize({ width: 853, height: 533 }) // what 150% leaves of that window
    await expect.poll(async () => await cut(page)).toBeGreaterThan(0)
    await page.locator(".brand").hover()
    await expect(tooltip).toHaveText(title)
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
    await expect.poll(async () => await cut(page)).toBe(0) // also with a newer version
    await expect.poll(async () => { // the arrow is at the end of the longest row
        const arrow = await sidebar.locator(".update").boundingBox()
        return Math.floor((await width() ?? 0) - (arrow?.x ?? 0) - (arrow?.width ?? 0))
    }).toBe(17)
    const open = await width() ?? 0
    expect((await collapse.boundingBox())?.x).toBe(open - 1)
    await collapse.click()
    await expect.poll(width).toBe(64)
    await expect.poll(turned).toBe("-180deg") // from 0, which is anticlockwise
    expect((await expand.boundingBox())?.x).toBe(63)
    expect(await heights()).toEqual(before)
    await page.reload()
    await expect.poll(width).toBe(64)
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
    await expect.poll(width).toBe(open)
    await expect.poll(turned).toMatch(/^(none|0deg)$/)
})
