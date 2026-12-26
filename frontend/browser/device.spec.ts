// Editing a device in its page, in a real browser.
import { expect, test } from "@playwright/test"
import { devices, problems, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

test("a device is edited in its page, and Cancel changes nothing", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:08", name: "Kettle" } })).json() as FoundDevice
    await page.goto(`/devices/${String(added.id)}`)
    const edit = page.getByRole("button", { name: "Edit" })
    await edit.click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(page.locator("form.device-header")).toBeFocused() // and no field
    await page.getByLabel("Name").fill("Teapot")
    await page.getByLabel("Notes").fill("Broken")
    await page.getByRole("button", { name: "Cancel" }).click()
    await expect(edit).toBeFocused()
    await expect(page.locator("h1")).toHaveText("Kettle")
    await expect(page.getByRole("heading", { name: "Notes" })).toHaveCount(0)

    await edit.click()
    await expect(page.getByLabel("Name")).toHaveValue("Kettle")
    await page.getByLabel("Notes").fill("In the kitchen")
    await page.getByLabel("Device type").selectOption("Phone")
    await page.getByLabel("Vendor").fill("Acme")
    await page.getByRole("button", { name: "Known" }).click()
    await expect(page.getByRole("button", { name: "New", exact: true })).toBeVisible()
    await page.getByLabel("Name").fill("Teapot")
    await page.route(`**/api/devices/${String(added.id)}`, route => route.fulfill({ status: 500, json: { error: "it broke" } }))
    await page.keyboard.press("Enter")
    await expect(page.getByRole("alert")).toHaveText(/it broke/i)
    await expect(page.getByLabel("Notes")).toHaveValue("In the kitchen")
    problems.length = 0 // the browser itself reports the failure
    await page.unroute(`**/api/devices/${String(added.id)}`)
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.locator("h1")).toHaveText("Teapot")
    await expect(page.locator(".notes")).toHaveText("In the kitchen")
    await expect(page.locator(".device-header .name-line").nth(1)).toHaveText("Phone") // below the name
    await expect(page.locator(".facts")).toContainText(/Vendor\s*Acme/)
    await page.getByRole("button", { name: "New: mark as no longer new" }).click()
    await expect(page.getByRole("button", { name: /^New/ })).toHaveCount(0)
    await expect(page.getByRole("alert")).toHaveCount(0)
    await request.delete(`/api/devices/${String(added.id)}`)
})

test("editing a device moves nothing in its header", async ({ page, request }) => {
    const find = async (): Promise<FoundDevice | undefined> => (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await expect.poll(find).toBeDefined() // the first scan
    const scanned = await find()
    const path = `/api/devices/${String(scanned?.id)}`
    const [type] = await (await request.get("/api/device-types")).json() as Array<{ id: number }>
    await request.patch(path, { data: { name: "Kettle", known: true, deviceTypeId: type?.id } })
    await page.goto(`/devices/${String(scanned?.id)}`)
    await page.locator(".device-page").evaluate(async opened => { await Promise.all(opened.getAnimations().map(one => one.finished)) })
    const places = async (): Promise<unknown[]> => await Promise.all([
        page.locator(".device-icon"), page.locator(".pill.online").first(), page.locator(".labels-line .pill").first(), page.locator(".facts"),
        page.locator(".facts > div").nth(2), page.locator(".device-buttons"), page.locator(".device-buttons button").first(),
        page.locator(".device-buttons button").last(), page.getByRole("heading", { name: "Uptime" }),
    ].map(one => one.boundingBox()))
    for (const labels of [{ deviceTypeId: type?.id }, { name: "" }]) {
        await request.patch(path, { data: labels })
        await page.reload()
        await expect(page.locator(".facts")).toContainText("%")
        await page.locator(".device-page").evaluate(async opened => { await Promise.all(opened.getAnimations().map(one => one.finished)) })
        const before = await places()
        await page.getByRole("button", { name: "Edit" }).click()
        await expect(page.locator(".pill.unset")).toHaveText(["Owner", "Room"])
        expect(await places()).toEqual(before)
        await page.getByRole("button", { name: "Cancel" }).click()
        await expect(page.locator(".pill.unset")).toHaveCount(0)
        expect(await places()).toEqual(before)
    }
    // A phone wraps what editing adds, but the buttons stay
    await page.setViewportSize({ width: 360, height: 800 })
    const buttons = page.locator(".device-buttons")
    const before = await buttons.boundingBox()
    await page.getByRole("button", { name: "Edit" }).click()
    expect(await buttons.boundingBox()).toEqual(before)
    await request.patch(path, { data: { deviceTypeId: null, known: false } })
})
