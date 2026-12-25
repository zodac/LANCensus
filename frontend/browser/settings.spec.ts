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
    await expect(page.getByText("Notification successfully sent")).toHaveClass("text-online")
    await save.click()
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible()
    await page.getByRole("button", { name: "Send a test" }).click()
    await expect(page.getByText("Notification successfully sent")).toBeVisible()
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

test("the notification settings can only be saved when one differs", async ({ page, request }) => {
    const url = "http://127.0.0.1:1/notify/secret"
    await request.patch("/api/notifications", { data: { url, tag: "network", offlineHours: 48 } })
    await page.goto("/settings")
    const save = page.locator(".panel", { hasText: "Apprise address" }).getByRole("button", { name: "Save" })
    await expect(save).toBeDisabled()
    const fields = [["Apprise address", url, "http://127.0.0.1:2"], ["Apprise tag", "network", ""], ["Hours offline", "48", "24"]] as const
    for (const [label, saved, other] of fields) {
        await page.getByLabel(label).fill(other)
        await expect(save, label).toBeEnabled()
        await page.getByLabel(label).fill(saved)
        await expect(save, label).toBeDisabled()
    }
    const event = page.getByLabel("A new device is found")
    await event.click()
    await expect(save).toBeEnabled()
    await event.click()
    await expect(save).toBeDisabled()
    await event.click()
    await save.click()
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible()
    await expect(save).toBeDisabled()
    await event.click()
    await expect(save).toBeEnabled()
    await save.click()
    await expect(save).toBeDisabled()
    await request.patch("/api/notifications", { data: { url: "" } })
})

test("the scan interval can be changed, also to a cron schedule", async ({ page, request }) => {
    const save = page.locator(".panel", { hasText: "Last scan" }).getByRole("button", { name: "Save" })
    const interval = page.getByLabel("Scan interval")
    const unit = page.getByLabel("Unit")
    await page.goto("/settings")
    await expect(interval).toHaveValue("5")
    await expect(unit).toHaveValue("s")
    await expect(save).toBeDisabled()
    await interval.fill("6")
    await expect(save).toBeEnabled()
    await interval.fill("5")
    await expect(save).toBeDisabled()
    await unit.selectOption("cron schedule")
    await interval.fill("sometimes")
    await save.click()
    await expect(page.getByRole("alert")).toContainText("The scan interval must be a time from 1s to 24h")
    expect(problems.splice(0)).toHaveLength(1) // the browser logs the refused request
    await interval.fill("*/20 * * * *")
    await save.click()
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible()
    await page.reload()
    await expect(interval).toHaveValue("*/20 * * * *")
    await expect(unit).toHaveValue("cron")
    await unit.selectOption("minutes")
    await interval.fill("7")
    await save.click()
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible()
    await page.reload()
    await expect(interval).toHaveValue("7")
    await expect(unit).toHaveValue("m")
    await expect(save).toBeDisabled()
    await unit.selectOption("seconds")
    await interval.fill("120")
    await save.click()
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible()
    await expect(interval).toHaveValue("2")
    await expect(unit).toHaveValue("m")
    await expect(save).toBeDisabled()
    await request.patch("/api/scanning", { data: { interval: "5s" } }) // as the other tests expect
})
