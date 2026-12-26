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

        test(`the labels, ${theme}`, async ({ page }) => {
            await page.emulateMedia({ colorScheme: theme })
            await page.goto("/labels")
            await shoot(page, `labels-${theme}`, true)
        })

        test(`the form of a device type, ${theme}`, async ({ page }) => {
            await page.setViewportSize({ width: 1280, height: 1000 }) // all of the form
            await page.emulateMedia({ colorScheme: theme })
            await page.goto("/labels")
            await page.getByRole("button", { name: "Edit Phone" }).click()
            const form = page.getByRole("dialog")
            await form.getByRole("radio", { name: "smartphone" }).waitFor()
            await page.evaluate(() => { (document.activeElement as HTMLElement | null)?.blur() })
            await page.waitForLoadState("networkidle") // the icons
            await form.screenshot({ path: `/out/device-type-${theme}.png`, animations: "disabled" })
        })

        test(`the settings, ${theme}`, async ({ page }) => {
            await page.emulateMedia({ colorScheme: theme })
            // The invented home's network, and not the one between the containers
            await page.route("**/api/status", async route => {
                const response = await route.fetch()
                const status = await response.json() as Record<string, unknown>
                const targets = [{ target: "eth0:192.168.1.0/24", found: 8, error: "", failingSince: null }]
                await route.fulfill({ response, json: { ...status, scanInterval: "5m", targets } })
            })
            await page.goto("/settings")
            await page.getByText("Working").waitFor()
            await shoot(page, `settings-${theme}`, true)
        })

        test(`the API, ${theme}`, async ({ page }) => {
            await page.emulateMedia({ colorScheme: theme })
            await page.goto("/api-docs")
            await page.frameLocator("iframe").locator(".opblock").first().waitFor()
            await shoot(page, `api-${theme}`, false)
        })

        // The app runs without a sign-in here, so only its answer about that is invented
        test(`the login page, ${theme}`, async ({ page }) => {
            await page.emulateMedia({ colorScheme: theme })
            await page.setViewportSize({ width: 800, height: 600 })
            await page.route("**/api/me", route => route.fulfill({
                json: { signIn: true, oidc: true, provider: "Authelia", password: true, user: null },
            }))
            await page.goto("/")
            await page.getByRole("link", { name: "Log in with Authelia" }).waitFor()
            await shoot(page, `login-${theme}`, false)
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
