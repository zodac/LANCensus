// The top bar's dark and light mode and user menu, in a real browser.
import { expect, test, type Locator } from "@playwright/test"
import { pretendToBe, sidewaysScroll, watchForProblems } from "./app"

watchForProblems()

test("the theme follows the browser", async ({ page }) => {
    const background = async (scheme: "dark" | "light"): Promise<string> => {
        await page.emulateMedia({ colorScheme: scheme })
        return await page.evaluate(() => getComputedStyle(document.body).backgroundColor)
    }
    await page.goto("/")
    expect(await background("dark")).toBe("rgb(15, 23, 42)")
    expect(await background("light")).toBe("rgb(241, 245, 249)")
})

test("a button switches between dark and light mode, and is remembered", async ({ page }) => {
    const [dark, light] = ["rgb(15, 23, 42)", "rgb(241, 245, 249)"] as const
    const button = page.getByRole("button", { name: "Dark mode" })
    const expectDark = async (on: boolean): Promise<void> => {
        await expect(page.locator("body")).toHaveCSS("background-color", on ? dark : light)
        await expect(button).toHaveAttribute("aria-pressed", String(on))
    }
    await pretendToBe(page, { name: "Zoë", role: "admin" })
    await page.emulateMedia({ colorScheme: "dark" })
    await page.goto("/")
    await expectDark(true)
    const left = async (item: Locator): Promise<number> => (await item.boundingBox())?.x ?? 0
    expect(await left(button)).toBeGreaterThan(await left(page.getByRole("button", { name: "Scan now" })))
    expect(await left(button)).toBeLessThan(await left(page.getByLabel("Logged in as Zoë")))
    await button.click()
    await expectDark(false)
    await page.reload()
    await expectDark(false)

    // Back at the browser's own, which is followed again
    await button.click()
    await expectDark(true)
    await page.emulateMedia({ colorScheme: "light" })
    await expectDark(false)
    await button.click()
    await expectDark(true)

    await page.setViewportSize({ width: 320, height: 640 })
    await expect(button).toBeVisible()
    expect(await sidewaysScroll(page)).toBe(0)
})

test("the page fades to the other theme, except with reduced motion", async ({ page }) => {
    await page.goto("/")
    const button = page.getByRole("button", { name: "Dark mode" })
    const fades = async (): Promise<boolean> => {
        const before = await button.getAttribute("aria-pressed")
        await button.click()
        await expect(button).not.toHaveAttribute("aria-pressed", before ?? "")
        return await page.evaluate(() => document.getAnimations().some(one => (one.effect as KeyframeEffect).pseudoElement?.startsWith("::view-transition") ?? false))
    }
    await page.emulateMedia({ reducedMotion: "reduce" })
    expect(await fades()).toBe(false)
    await page.emulateMedia({ reducedMotion: "no-preference" })
    await expect.poll(fades).toBe(true)
})

test("Escape closes the user menu, and only that", async ({ page }) => {
    await pretendToBe(page, { name: "Zoë", role: "admin" })
    await page.goto("/")
    const box = page.locator("tbody:not(.hidden-row) tr").first().getByRole("checkbox")
    await box.check()
    const menu = page.getByLabel("Logged in as Zoë")
    await menu.click()
    await expect(page.getByRole("button", { name: "Log out" })).toBeVisible()
    await page.keyboard.press("Tab")
    await page.keyboard.press("Escape")
    await expect(page.getByRole("button", { name: "Log out" })).toBeHidden()
    await expect(menu).toBeFocused()
    await expect(box).toBeChecked()
    await page.keyboard.press("Escape")
    await expect(box).not.toBeChecked()
})
