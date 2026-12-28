// Devices with a randomised MAC, in a real browser.
import { expect, test, type APIRequestContext } from "@playwright/test"
import { devices, opened, pretendToBe, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

const what = "This device is using a randomised MAC address, which is a common privacy feature for some devices, like smartphones and laptops."
const review = `${what} This may be a device that is already listed, so review the list and merge the devices if needed.`
const NEW = "DA:11:22:00:00:C1"
const OLD = "DA:11:22:00:00:C2"
const REAL = "00:11:22:00:00:C3"

let ids: number[] = []

async function add(request: APIRequestContext, mac: string, name: string, known: boolean): Promise<void> {
    const { id } = await (await request.post("/api/devices", { data: { mac, name } })).json() as FoundDevice
    await request.patch(`/api/devices/${String(id)}`, { data: { known } })
    ids.push(id)
}

test.beforeEach(async ({ request }) => {
    ids = []
    await add(request, NEW, "", false)
    await add(request, OLD, "Ben's phone", true)
    await add(request, REAL, "Ben's tablet", false)
})

test.afterEach(async ({ request }) => {
    for (const { id } of await devices(request)) {
        if (ids.includes(id)) {
            await request.delete(`/api/devices/${String(id)}`)
        }
    }
})

test("the list marks a randomised MAC, and more so while the device is new", async ({ page }) => {
    await page.goto("/")
    const row = (mac: string): ReturnType<typeof page.locator> => page.locator("tbody:not(.hidden-row) tr").filter({ hasText: mac })
    await expect(row(NEW)).toHaveClass(/randomised/)
    await expect(row(NEW).getByRole("img", { name: review })).toHaveClass(/text-randomised/)
    await expect(row(OLD)).not.toHaveClass(/randomised/)
    await expect(row(OLD).getByRole("img", { name: what, exact: true })).not.toHaveClass(/text-randomised/)
    await expect(row(REAL)).toBeVisible()
    await expect(row(REAL).locator(".randomised-icon")).toHaveCount(0)
    await row(NEW).locator(".randomised-icon").hover()
    await expect(page.locator("[popover]").filter({ hasText: review })).toBeVisible()
    await row(NEW).getByRole("button", { name: /^New/ }).click()
    await expect(row(NEW)).not.toHaveClass(/randomised/)
})

test("a device is merged from its page with one that is searched for", async ({ page, request }) => {
    await page.goto(`/devices/${String(ids[0])}`)
    await expect(page.locator(".randomised-hint")).toContainText(review)
    await page.getByRole("button", { name: "Merge with…" }).click()
    const dialog = page.getByRole("dialog")
    const merge = dialog.getByRole("button", { name: "Merge" })
    await expect(merge).toBeDisabled()
    const list = dialog.getByRole("radiogroup", { name: "Merge with" })
    await expect(list.getByText("Ben's tablet")).toBeVisible()
    await expect(list.getByText(NEW)).toHaveCount(0)
    await dialog.getByRole("searchbox").fill("ben's phone")
    await page.keyboard.press("Enter")
    await expect(list.getByRole("radio")).toHaveCount(1)
    await list.getByRole("radio").check()
    await expect(dialog.getByRole("group").getByRole("radio", { name: /^Ben's phone/ })).toBeChecked() // the known one
    await merge.click()
    await expect(dialog).toBeHidden()
    await expect(page).toHaveURL(new RegExp(`/devices/${String(ids[1])}$`))
    await expect(page.locator("h1")).toHaveText("Ben's phone")
    await expect(page.locator(".randomised-hint p")).toHaveText(what)
    const merged = (await devices(request)).find(device => device.id === ids[1])
    expect(merged?.macs.map(one => one.mac.toUpperCase())).toEqual([NEW, OLD])
    expect((await devices(request)).some(device => device.id === ids[0])).toBe(false)
})

test("many devices to merge with have pages, and many MACs are only counted", async ({ page }) => {
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const all = await response.json() as Array<FoundDevice & { name: string }>
        const copied = all.find(device => device.id === ids[2])
        const copies = Array.from({ length: 5000 }, (_, at) => ({
            ...copied, id: 100_000 + at, name: `Copy ${String(at + 1).padStart(4, "0")}`,
            macs: Array.from({ length: at === 0 ? 6 : 1 }, (_, mac) => ({ ...copied?.macs[0], mac: `00:11:33:0${String(mac)}:${String(Math.floor(at / 100)).padStart(2, "0")}:${String(at % 100).padStart(2, "0")}` })),
        }))
        await route.fulfill({ response, json: [...all.filter(device => device.id === ids[0]), ...copies] })
    })
    await page.goto(`/devices/${String(ids[0])}`)
    await page.getByRole("button", { name: "Merge with…" }).click()
    const dialog = page.getByRole("dialog", { name: "Merge Unnamed device with…" })
    const list = dialog.getByRole("radiogroup", { name: "Merge with" })
    const pages = dialog.getByRole("navigation", { name: "Pages of devices" })
    await expect(list.getByRole("radio")).toHaveCount(25)
    await expect(pages).toContainText("1–25 of 5000")
    await expect(list.locator("label").first()).toContainText("00:11:33:00:00:00 +5")
    expect(await list.evaluate(element => element.scrollHeight > element.clientHeight)).toBe(true)
    await list.evaluate(element => { element.scrollTo(0, 500) })
    await pages.getByRole("button", { name: "Next page" }).click()
    await expect(list.locator("label").first()).toContainText("Copy 0026")
    expect(await list.evaluate(element => element.scrollTop)).toBe(0)
    await list.getByRole("radio").first().check()
    await pages.getByRole("button", { name: "Next page" }).click()
    await expect(dialog.getByRole("group").getByRole("radio", { name: /^Copy 0026/ })).toBeVisible() // still chosen
    await dialog.getByRole("searchbox").fill("copy 4999")
    await expect(list.getByRole("radio")).toHaveCount(1)
    await expect(pages).toHaveCount(0)
})

test("a viewer isn't told to merge, and a real MAC has no hint", async ({ page }) => {
    await page.goto(`/devices/${String(ids[2])}`)
    await expect(page.locator("h1")).toHaveText("Ben's tablet")
    await expect(page.locator(".randomised-hint")).toHaveCount(0)
    await pretendToBe(page, { name: "Zoë", role: "viewer" })
    await page.goto(`/devices/${String(ids[0])}`)
    await expect(page.locator(".randomised-hint")).toHaveText(what)
    await expect(page.getByRole("button", { name: "Merge with…" })).toHaveCount(0)
})

test.describe("with a finger", () => {
    test.use({ hasTouch: true, viewport: { width: 390, height: 800 } })

    test("a tap on the icon explains it, and doesn't open the device", async ({ page }) => {
        await page.goto("/")
        await opened(page)
        await page.locator("tbody:not(.hidden-row) tr").filter({ hasText: NEW }).locator(".randomised-icon").tap()
        await expect(page.locator("[popover]").filter({ hasText: review })).toBeVisible()
        await expect(page).toHaveURL(/\/$/)
    })
})
