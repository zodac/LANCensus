// The Settings page, in a real browser.
import { expect, test } from "@playwright/test"
import { problems, watchForProblems } from "./app"

watchForProblems()

test("the notification settings can be changed, and tested", async ({ page }) => {
    const tested: unknown[] = []
    await page.route("**/api/notifications/test", async route => {
        tested.push(route.request().postDataJSON())
        await route.fulfill({ status: 204 })
    })
    await page.goto("/")
    await page.getByRole("link", { name: "Settings" }).click()
    await expect(page.locator("h1")).toHaveText("Settings")
    const save = page.locator(".panel", { hasText: "Apprise address" }).getByRole("button", { name: "Save" })
    const deleted = page.getByLabel("A device is deleted")
    const moved = page.getByLabel("has a new IP address")
    await expect(deleted).toBeChecked()
    await expect(moved).not.toBeChecked()
    await expect(page.getByRole("button", { name: "Send a test" })).toHaveCount(0)

    // Without an address there is nothing to choose
    const options = [deleted, moved, page.getByLabel("Hours offline"), page.getByLabel("Apprise tag")]
    for (const option of options) {
        await expect(option).toBeDisabled()
    }
    await page.getByLabel("Apprise address").fill("apprise:8000")
    for (const option of options) {
        await expect(option).toBeEnabled()
    }

    await deleted.uncheck()
    await moved.check()
    await page.getByLabel("Hours offline").fill("48")
    await page.getByLabel("Apprise tag").fill("network")
    await save.click()
    await expect(page.getByRole("alert")).toHaveText("The address must be a full one starting with http:// or https://")
    expect(problems.splice(0)).toHaveLength(1) // the browser logs the refused request
    await page.getByLabel("Apprise address").fill("http://127.0.0.1:1/notify/secret")
    await page.getByRole("button", { name: "Send a test" }).click() // before it is saved
    await expect(page.getByText("Apprise accepted it.")).toBeVisible()
    await save.click()
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible()
    await page.getByRole("button", { name: "Send a test" }).click()
    await expect(page.getByText("Apprise accepted it.")).toBeVisible()
    expect(tested).toEqual([{ tag: "network", url: "http://127.0.0.1:1/notify/secret" }, { tag: "network", url: "http://127.0.0.1:1/notify/secret" }])

    await page.reload()
    await expect(moved).toBeChecked()
    await expect(deleted).not.toBeChecked()
    await expect(page.getByLabel("Hours offline")).toHaveValue("48")
    await expect(page.getByLabel("Apprise tag")).toHaveValue("network")
    await expect(page.getByLabel("Apprise address")).toHaveValue("http://127.0.0.1:1/notify/secret")
    await page.getByLabel("Apprise address").fill("")
    await expect(page.getByRole("button", { name: "Send a test" })).toHaveCount(0)
    await save.click()
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible()
    await expect(deleted).toBeDisabled()
})
