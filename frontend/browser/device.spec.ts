// Editing a device in its page, in a real browser.
import { expect, test } from "@playwright/test"
import { changesOf, devices, opened, pick, problems, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

test("a device is edited in its page, and Cancel changes nothing", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:08", name: "Kettle" } })).json() as FoundDevice
    await page.goto(`/devices/${String(added.id)}`)
    const edit = page.getByRole("button", { name: "Edit", exact: true })
    await edit.click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(page.locator("form.device-header")).toBeFocused() // and no field
    await page.getByLabel("Name", { exact: true }).fill("Teapot")
    await page.getByLabel("Notes").fill("Broken")
    await page.getByRole("button", { name: "Cancel" }).click()
    await expect(edit).toBeFocused()
    await expect(page.locator("h1")).toHaveText("Kettle")
    await expect(page.getByRole("heading", { name: "Notes" })).toHaveCount(0)

    await edit.click()
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Kettle")
    await page.getByLabel("Notes").fill("In the kitchen")
    await pick(page, "Device type", "Phone")
    await page.getByLabel("Vendor").fill("Acme")
    await page.getByRole("button", { name: "Known" }).click()
    await expect(page.getByRole("button", { name: "New", exact: true })).toBeVisible()
    await page.getByLabel("Name", { exact: true }).fill("Teapot")
    await page.route(`**/api/devices/${String(added.id)}`, route => route.fulfill({ status: 500, json: { error: "it broke" } }))
    await page.keyboard.press("Enter")
    await expect(page.getByRole("alert")).toHaveText(/it broke/i)
    await expect(page.getByLabel("Notes")).toHaveValue("In the kitchen")
    problems.length = 0 // the browser itself reports the failure
    await page.unroute(`**/api/devices/${String(added.id)}`)
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.locator("h1")).toHaveText("Teapot")
    await expect(page.locator(".notes")).toHaveText("In the kitchen")
    await expect(page.locator(".device-header .name-line")).toHaveText(/^Teapot.*NewPhone$/) // all on one line
    await expect(page.locator(".facts")).toContainText(/Vendor\s*Acme/)
    await page.getByRole("button", { name: "New: mark as no longer new" }).click()
    await expect(page.getByRole("button", { name: /^New/ })).toHaveCount(0)
    await expect(page.getByRole("alert")).toHaveCount(0)
    await request.delete(`/api/devices/${String(added.id)}`)
})

test("a pencil or a label starts editing in its field", async ({ page, request }) => {
    const [type] = await (await request.get("/api/device-types")).json() as Array<{ id: number, name: string }>
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:09", name: "Kettle" } })).json() as FoundDevice
    const path = `/api/devices/${String(added.id)}`
    await request.patch(path, { data: { vendorName: "Acme", dnsName: "kettle.lan", notes: "Broken", deviceTypeId: type?.id } })
    await page.goto(`/devices/${String(added.id)}`)
    await opened(page)
    await expect(page.locator(".facts")).toContainText("No data")
    const cancel = page.getByRole("button", { name: "Cancel" })
    const pencils = page.locator(".pencil:visible")
    const places = async (): Promise<unknown[]> => await Promise.all([
        page.locator(".pill.offline, .pill.unknown").first(), page.locator(".device-header .pill.label").first(), page.locator(".facts"), page.getByRole("heading", { name: "Notes" }),
    ].map(one => one.boundingBox()))
    const before = await places()
    for (const [pencil, field, value] of [["name", "Name", "Kettle"], ["DNS name", "DNS name", "kettle.lan"], ["vendor", "Vendor", "Acme"], ["notes", "Notes", "Broken"]] as const) {
        await page.getByRole("button", { name: `Edit ${pencil}`, exact: true }).click()
        const input = page.getByRole("textbox", { name: field, exact: true })
        await expect(input).toBeFocused()
        await expect(pencils).toHaveCount(0)
        expect(await places(), pencil).toEqual(before)
        await page.keyboard.type("!")
        await expect(input).toHaveValue(`${value}!`) // after the text that is there
        await cancel.click()
        await expect(pencils).toHaveCount(4)
    }

    // A label opens its list, also while Delete waits for its confirmation
    await page.getByRole("button", { name: "Delete" }).click()
    await page.getByRole("button", { name: `Edit device type: ${type?.name ?? ""}` }).click()
    await expect(page.getByRole("button", { name: "Confirm" })).toHaveCount(0)
    await expect(page.getByRole("option", { name: type?.name ?? "", exact: true })).toBeFocused()
    await page.getByRole("option", { name: "No device type" }).click()
    await expect(page.getByRole("button", { name: /^Device type: / })).toBeFocused()
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.locator(".device-header .pill.label")).toHaveCount(0)
    await request.delete(path)
})

test("saving sends only what was changed, and nothing at all without a change", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:08", name: "Kettle" } })).json() as FoundDevice
    await page.goto(`/devices/${String(added.id)}`)
    const sent = changesOf(page)
    const edit = page.getByRole("button", { name: "Edit", exact: true })
    const save = page.getByRole("button", { name: "Save" })
    const name = page.getByLabel("Name", { exact: true })
    for (let time = 0; time < 3; time++) {
        await edit.click()
        await name.fill("Teapot")
        await name.fill("Kettle") // and back again
        await save.click()
        await expect(edit).toBeFocused()
    }
    expect(sent).toEqual([])
    // What was changed elsewhere meanwhile stays
    await edit.click()
    await request.patch(`/api/devices/${String(added.id)}`, { data: { notes: "From elsewhere" } })
    await name.fill("Teapot")
    await save.click()
    await expect(page.locator("h1")).toHaveText("Teapot")
    await expect(page.locator(".notes")).toHaveText("From elsewhere")
    expect(sent).toEqual([["PATCH", { name: "Teapot" }]])
    await request.delete(`/api/devices/${String(added.id)}`)
})

test("editing a device moves nothing in its header", async ({ page, request }) => {
    const find = async (): Promise<FoundDevice | undefined> => (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await expect.poll(find).toBeDefined() // the first scan
    const scanned = await find()
    const path = `/api/devices/${String(scanned?.id)}`
    const [type] = await (await request.get("/api/device-types")).json() as Array<{ id: number }>
    const roomId = (await (await request.post("/api/rooms", { data: { name: "Pantry" } })).json() as { id: number }).id
    await request.patch(path, { data: { name: "Kettle", known: true, deviceTypeId: type?.id } })
    await page.goto(`/devices/${String(scanned?.id)}`)
    await opened(page)
    const places = async (): Promise<unknown[]> => await Promise.all([
        page.locator(".device-icon"), page.locator(".pill.online").first(), page.locator(".pill.known"), page.locator(".pill.label").first(), page.locator(".facts"),
        page.locator(".facts > div").nth(2), page.locator(".device-buttons"), page.locator(".device-buttons button").first(),
        page.locator(".device-buttons button").last(), page.getByRole("heading", { name: "Uptime" }),
    ].map(one => one.boundingBox()))
    for (const labels of [{ deviceTypeId: type?.id }, { name: "" }, { roomId, deviceTypeId: null }]) {
        await request.patch(path, { data: labels })
        await page.reload()
        await expect(page.locator(".facts")).toContainText("%")
        await opened(page)
        const before = await places()
        await page.getByRole("button", { name: "Edit", exact: true }).click()
        await expect(page.locator(".pill.unset")).toHaveText("roomId" in labels ? ["Device type", "Owner"] : ["Owner", "Room"])
        expect(await places()).toEqual(before)
        await page.getByRole("button", { name: "Cancel" }).click()
        await expect(page.locator(".pill.unset")).toHaveCount(0)
        expect(await places()).toEqual(before)
    }
    // A phone wraps what editing adds, but the buttons stay
    await page.setViewportSize({ width: 360, height: 800 })
    const buttons = page.locator(".device-buttons")
    const before = await buttons.boundingBox()
    await page.getByRole("button", { name: "Edit", exact: true }).click()
    expect(await buttons.boundingBox()).toEqual(before)
    await request.patch(path, { data: { deviceTypeId: null, known: false } })
    await request.delete(`/api/rooms/${String(roomId)}`)
})

test("a focused field in the header covers nothing beside it", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    const path = `/api/devices/${String(wifi?.id)}`
    await request.patch(path, { data: { name: "Laptop", vendorName: "Acme" } })
    await page.route("**/api/devices", async route => {
        const found = await (await route.fetch()).json() as Array<{ macs: object[] }>
        await route.fulfill({ json: found.map(device => ({ ...device, macs: device.macs.map(mac => ({ ...mac, vendor: "Scanned vendor" })) })) })
    })
    await page.goto(`/devices/${String(wifi?.id)}`)
    await page.getByRole("button", { name: "Edit", exact: true }).click()
    await opened(page)
    // As far as its outline goes
    const edges = async (label: string): Promise<{ right: number, bottom: number }> => {
        const field = page.getByLabel(label, { exact: true })
        await field.focus()
        return await field.evaluate(input => {
            const { right, bottom } = input.getBoundingClientRect()
            const { outlineWidth, outlineOffset } = getComputedStyle(input)
            const outline = parseFloat(outlineWidth) + parseFloat(outlineOffset)
            return { right: right + outline, bottom: bottom + outline }
        })
    }
    expect((await edges("Vendor")).bottom).toBeLessThan((await page.locator(".scanned").boundingBox())?.y ?? 0)
    expect((await edges("Name")).right).toBeLessThan(((await page.locator(".device-header .pill.online").boundingBox())?.x ?? 0) - 2)
    await request.patch(path, { data: { name: "", vendorName: "" } })
})

test("the network tools are side by side if there is room", async ({ page, request }) => {
    const [first] = await devices(request)
    await page.goto(`/devices/${String(first?.id)}`)
    for (const [width, beside] of [[1280, true], [390, false]] as const) {
        await page.setViewportSize({ width, height: 800 })
        await opened(page)
        const [wake, scan] = [await page.getByRole("heading", { name: "Wake on LAN" }).boundingBox(), await page.getByRole("heading", { name: "Port Scan" }).boundingBox()]
        expect(wake?.y === scan?.y, String(width)).toBe(beside)
    }
})
