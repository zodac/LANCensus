// The API page, whose frame has Swagger UI, in a real browser.
import { expect, test } from "@playwright/test"
import { devices, problems, sidewaysScroll, watchForProblems } from "./app"

watchForProblems()

test("the API page describes the API inside the app, and sends requests", async ({ page, request }) => {
    // This is the first test, and a page that is opened before the first scan ends shows its devices only a minute later
    await expect.poll(async () => (await devices(request)).length, { timeout: 15_000 }).toBeGreaterThan(0)
    await page.goto("/")
    await page.getByRole("navigation").getByRole("link", { name: "API" }).click()
    await expect(page).toHaveURL("/api-docs")
    const docs = page.frameLocator("iframe")
    await expect(docs.getByRole("heading", { name: /^LANCensus API/ })).toContainText(/\d+\.\d+\.\d+/)
    const status = docs.locator(".opblock").filter({ hasText: "Get the version and the state of the scans" })
    await status.getByRole("button").first().click()
    await status.getByRole("button", { name: "Try it out" }).click()
    await status.getByRole("button", { name: "Execute" }).click()
    await expect(status.locator(".live-responses-table .response-col_status").last()).toContainText("200")
    await expect(status.locator(".live-responses-table")).toContainText('"scanInterval"')
    // One that changes something isn't taken for another site's
    const scan = docs.locator(".opblock-post").filter({ hasText: "Scan now" })
    await scan.getByRole("button").first().click()
    await scan.getByRole("button", { name: "Try it out" }).click()
    await scan.getByRole("button", { name: "Execute" }).click()
    await expect(scan.locator(".live-responses-table .response-col_status").last()).toContainText("202")
    // The sidebar and top bar are still there
    await page.getByRole("link", { name: "Devices" }).click()
    await expect(page.locator("tbody tr").first()).toBeVisible()
})

test("a lock marks what needs a login, if there is one", async ({ page }) => {
    const docs = page.frameLocator("iframe")
    const locks = docs.getByRole("img", { name: "Needs a login" })
    await page.goto("/api-docs")
    await expect(docs.locator(".opblock").first()).toBeVisible()
    await expect(locks).toHaveCount(0) // this app has no sign-in
    await page.route("**/api/openapi.json", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...await response.json() as object, security: [{ session: [] }] } })
    })
    await page.reload()
    await expect(docs.locator(".opblock").filter({ hasText: "List the devices" }).getByRole("img", { name: "Needs a login" })).toBeVisible()
    // Four are open. The three of the API keys say for themselves what they need, and this app without a sign-in says nothing
    expect(await locks.count()).toBe(await docs.locator(".opblock").count() - 7)
    await expect(docs.getByRole("button", { name: /authoriz/i })).toHaveCount(0)
})

test("every request in the API page can be opened", async ({ page }) => {
    await page.goto("/api-docs")
    const docs = page.frameLocator("iframe")
    const all = docs.locator(".opblock")
    await expect(all.first()).toBeVisible()
    // All at once, as each click with the mouse would wait for the page to settle
    const count = await all.evaluateAll(found => {
        found.forEach(one => one.querySelector("button")?.click())
        return found.length
    })
    expect(count).toBeGreaterThan(30)
    // Drawing them all takes over 5 seconds on a slow machine, such as GitHub's
    await expect(all.getByRole("heading", { name: "Responses", exact: true })).toHaveCount(count, { timeout: 20_000 })
    await expect(docs.locator(".errors-wrapper")).toHaveCount(0)
})

test("the API page fills the window, and follows the theme", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "dark" })
    await page.goto("/api-docs")
    const docs = page.frameLocator("iframe")
    await expect(docs.locator(".opblock").first()).toBeVisible()
    await expect(docs.locator(".swagger-ui").first()).toHaveCSS("background-color", "rgb(30, 41, 59)")
    await page.getByRole("button", { name: "Dark mode" }).click()
    await expect(docs.locator(".swagger-ui").first()).toHaveCSS("background-color", "rgb(255, 255, 255)")
    for (const [width, padding] of [[1280, 24], [390, 12], [320, 12]] as const) {
        await page.setViewportSize({ width, height: 800 })
        const frame = await page.locator(".api-docs").boundingBox()
        expect((frame?.x ?? 0) + (frame?.width ?? 0), String(width)).toBeCloseTo(width - padding, 0)
        expect((frame?.y ?? 0) + (frame?.height ?? 0), String(width)).toBeCloseTo(800 - padding, 0)
        expect(await sidewaysScroll(page), String(width)).toBe(0)
        expect(await page.evaluate(() => document.documentElement.scrollHeight - document.documentElement.clientHeight), String(width)).toBe(0)
    }
})

test("the API page's requests open with an animation once they are drawn, unless the browser asks for none", async ({ page }) => {
    await page.addInitScript(() => {
        const watched = window as unknown as { opened: number }
        const animate = Element.prototype.animate
        watched.opened = 0
        Element.prototype.animate = function (...how): Animation {
            watched.opened += this instanceof HTMLIFrameElement ? 1 : 0
            return animate.apply(this, how)
        }
    })
    const opened = async (): Promise<number> => await page.evaluate(() => (window as unknown as { opened: number }).opened)
    let release = (): void => undefined
    const held = new Promise<void>(resolve => { release = resolve })
    await page.route("**/api/openapi.json", async route => {
        await held
        await route.continue()
    })
    await page.goto("/api-docs")
    // Swagger UI has started, and waits for the description
    await expect(page.frameLocator("iframe").locator(".swagger-ui").first()).toBeAttached()
    await expect(page.locator("iframe")).toBeHidden()
    expect(await opened()).toBe(0)
    release()
    await expect(page.locator("iframe")).toBeVisible()
    await expect(page.frameLocator("iframe").locator(".opblock").first()).toBeVisible()
    expect(await opened()).toBe(1)
    await page.emulateMedia({ reducedMotion: "reduce" })
    await page.reload()
    await expect(page.locator("iframe")).toBeVisible()
    expect(await opened()).toBe(0)
})

test("the API page says so if its description can't be read", async ({ page }) => {
    const answers = [{ status: 500, body: "" }, { status: 200, body: "{" }]
    for (const [index, text] of ["Failed to load API definition", "Errors"].entries()) {
        await page.route("**/api/openapi.json", route => route.fulfill({ contentType: "application/json", ...answers[index] }))
        await page.goto("/api-docs")
        await expect(page.frameLocator("iframe").getByRole("heading", { name: text }).first()).toBeVisible()
    }
    problems.length = 0 // the browser itself reports the failures
})

test("the API page is never white in dark mode while it loads", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "dark" })
    let release = (): void => undefined
    const held = new Promise<void>(resolve => { release = resolve })
    // The frame has its page, and waits for its script
    await page.route("**/assets/swagger-ui*.js", async route => {
        await held
        await route.continue()
    })
    await page.goto("/")
    await page.getByRole("navigation").getByRole("link", { name: "API" }).click()
    await expect(page.locator(".api-docs")).toHaveCSS("background-color", "rgb(30, 41, 59)")
    await expect(page.locator("iframe")).toBeHidden()
    release()
    await expect(page.locator("iframe")).toBeVisible()
    await expect(page.frameLocator("iframe").locator("html")).toHaveCSS("background-color", "rgb(30, 41, 59)")
})
