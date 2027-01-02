// What the app shows for what somebody did.
import { expect, test, type Locator } from "@playwright/test"
import { devices, watchForProblems } from "./app"

watchForProblems()

test("what worked is said where it was done, and fades", async ({ page, request }) => {
    const [first] = await devices(request)
    const device = `/devices/${String(first?.id)}`
    await page.clock.install()
    await page.route("**/api/devices/*/wake", route => route.fulfill({ status: 204 }))
    await page.goto(device)
    const notes = page.locator(".panel", { has: page.getByRole("heading", { name: "Notes" }) })
    await page.getByRole("button", { name: "Edit notes" }).click()
    await page.getByLabel("Notes", { exact: true }).fill("In the cupboard")
    await page.getByRole("button", { name: "Save notes" }).click()
    await expect(notes.getByText("Saved", { exact: true })).toBeVisible()
    await expect(page.getByText("Saved", { exact: true })).toHaveCount(1)
    await page.getByRole("button", { name: "Wake up" }).click()
    await expect(page.getByText(/^Sent\./)).toHaveClass("text-online")
    await page.clock.runFor(11_000)
    await expect(page.getByText(/^Sent\./)).toHaveCount(0)
    await expect(page.getByText("Saved", { exact: true })).toHaveCount(0)
    await request.patch(`/api${device}`, { data: { notes: "" } })
})

test("what was clicked has no focus ring until a key is used", async ({ page }) => {
    const ring = async (of: Locator): Promise<string> => await of.evaluate(element => getComputedStyle(element).outlineStyle)
    await page.goto("/")
    const theme = page.locator(".top-bar").getByRole("button").last()
    await theme.click()
    await expect(theme).toBeFocused()
    await page.keyboard.press("Shift") // as in a shortcut of the system. Chrome takes it for using the page by keyboard
    expect(await theme.evaluate(element => element.matches(":focus-visible"))).toBe(true)
    await theme.evaluate(element => element.dispatchEvent(new FocusEvent("focusout", { bubbles: true }))) // as when another window takes the focus
    expect(await ring(theme)).toBe("none")
    await page.keyboard.press("Shift+Tab")
    await page.keyboard.press("Tab")
    await expect(theme).toBeFocused()
    expect(await ring(theme)).toBe("solid")
})
