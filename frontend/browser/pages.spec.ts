// The pages of the device list, in a real browser.
import { expect, test } from "@playwright/test"
import { sidewaysScroll, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

test("the list has pages, whose size the browser remembers", async ({ page, request }) => {
    const names = Array.from({ length: 60 }, (_, index) => `Paged ${String(index + 1).padStart(2, "0")}${index === 59 ? " with quite a long name" : ""}`)
    const added: FoundDevice[] = []
    for (const [index, name] of names.entries()) {
        const mac = `00:11:22:00:01:${index.toString(16).padStart(2, "0")}`
        added.push(await (await request.post("/api/devices", { data: { mac, name } })).json() as FoundDevice)
    }
    try {
        await page.goto("/")
        await page.getByLabel("Search devices").fill("paged")
        await page.getByRole("button", { name: "Device", exact: true }).click()
        const rows = page.locator("tbody:not(.hidden-row) tr")
        const pager = page.getByRole("navigation", { name: "Pages of the list" })
        const next = pager.getByRole("button", { name: "Next page" })
        const widths = async (): Promise<number[]> => await page.locator("thead th").evaluateAll(cells => cells.map(cell => cell.getBoundingClientRect().width))
        await expect(rows).toHaveCount(25)
        await expect(pager).toContainText("1–25 of 60")
        await expect(page.locator(".tile").first()).toContainText("60")
        const all = await widths()

        // Ticks stay on other pages, and the box in the header is only for this one
        await rows.first().getByRole("checkbox").check()
        await next.click()
        await expect(rows.first()).toContainText("Paged 26")
        expect(await widths()).toEqual(all)
        await page.getByLabel("Select all on this page").check()
        await expect(page.getByRole("group", { name: "Selected devices" })).toContainText("26 selected, 1 on other pages")
        await page.getByLabel("Select all on this page").uncheck()
        await expect(page.getByRole("group", { name: "Selected devices" })).toContainText("1 selected, 1 on other pages")
        await page.getByRole("button", { name: "Clear" }).click()

        // A device's page leads back to the same page
        await rows.first().getByRole("link").first().click()
        await page.getByRole("link", { name: "Devices", exact: true }).click()
        await expect(rows.first()).toContainText("Paged 26")
        await next.click()
        await expect(rows).toHaveCount(10)
        await expect(next).toHaveAttribute("aria-disabled", "true")

        // Another search or size starts at the first page
        await page.getByLabel("Search devices").fill("paged quite")
        await expect(rows).toHaveCount(1)
        await page.getByLabel("Search devices").fill("paged")
        await pager.getByLabel("Devices per page").selectOption("50")
        await expect(rows).toHaveCount(50)
        await page.reload()
        await expect(pager.getByLabel("Devices per page")).toHaveValue("50")
        await expect(rows).toHaveCount(50)

        for (const width of [320, 390]) {
            await page.setViewportSize({ width, height: 640 })
            expect(await sidewaysScroll(page), String(width)).toBe(0)
            const [before, after] = [await pager.getByRole("button", { name: "Previous page" }).boundingBox(), await next.boundingBox()]
            expect(after?.y, String(width)).toBe(before?.y)
        }
    } finally {
        for (const { id } of added) {
            await request.delete(`/api/devices/${String(id)}`)
        }
    }
})
