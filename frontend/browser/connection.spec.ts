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
