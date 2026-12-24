// The README's screenshots. It names each file, so change it with them.
import { test, type Page } from "@playwright/test"

// whole: all of the page, in a window as high as that, so that the sidebar is too
async function shoot(page: Page, name: string, whole: boolean): Promise<void> {
    await page.locator("main .panel").first().waitFor()
    await page.evaluate(() => { (document.activeElement as HTMLElement | null)?.blur() })
    if (whole) {
        const height = await page.evaluate(() => document.documentElement.scrollHeight)
        await page.setViewportSize({ width: page.viewportSize()?.width ?? 0, height })
    }
    await page.screenshot({ path: `/out/${name}.png`, animations: "disabled" })
}

async function openLaptop(page: Page): Promise<void> {
    await page.goto("/")
    await page.getByRole("link", { name: "Alice's laptop" }).click()
    await page.locator(".facts").getByText("%").waitFor()
}

test.describe("on a computer", () => {
    test.use({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 1.5 })

    for (const theme of ["dark", "light"] as const) {
        test(`the devices, ${theme}`, async ({ page }) => {
            await page.emulateMedia({ colorScheme: theme })
            await page.goto("/")
            await shoot(page, `devices-${theme}`, true)
        })

        test(`a device, ${theme}`, async ({ page }) => {
            await page.emulateMedia({ colorScheme: theme })
            await openLaptop(page)
            await shoot(page, `device-${theme}`, true)
        })
    }
})

test.describe("on a phone", () => {
    test.use({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, colorScheme: "dark" })

    test("the devices", async ({ page }) => {
        await page.goto("/")
        await shoot(page, "devices-phone", false)
    })

    test("a device", async ({ page }) => {
        await openLaptop(page)
        await shoot(page, "device-phone", false)
    })
})
