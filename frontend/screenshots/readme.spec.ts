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
    await page.screenshot({ path: `/out/${name}.png` })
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

        // Taken from the form that adds a category, so that it always shows every icon there is
        test(`the icons, ${theme}`, async ({ page }) => {
            await page.emulateMedia({ colorScheme: theme })
            await page.goto("/labels")
            await page.getByRole("button", { name: "Add" }).first().click()
            await page.getByRole("group", { name: "Icon" }).waitFor()
            await page.evaluate(() => {
                const sheet = document.createElement("main")
                sheet.id = "icons"
                Object.assign(sheet.style, { display: "grid", gridTemplateColumns: "repeat(7, 1fr)", gap: "24px 8px", width: "800px", padding: "24px" })
                for (const label of document.querySelectorAll<HTMLElement>("fieldset.picker label:has(svg)")) {
                    const cell = document.createElement("div")
                    Object.assign(cell.style, { display: "grid", justifyItems: "center", gap: "8px" })
                    const drawing = label.querySelector("svg")
                    if (drawing) {
                        Object.assign(drawing.style, { width: "36px", height: "36px" })
                        cell.append(drawing, label.title)
                    }
                    sheet.append(cell)
                }
                document.body.replaceChildren(sheet)
            })
            await page.locator("#icons").screenshot({ path: `/out/icons-${theme}.png` })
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
