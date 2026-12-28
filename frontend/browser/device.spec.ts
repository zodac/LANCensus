// Editing a device in its page, in a real browser.
import { expect, test } from "@playwright/test"
import { changesOf, devices, opened, pick, problems, retype, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

test("each field of a device is edited where it is, and saved by itself", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:08", name: "Kettle" } })).json() as FoundDevice
    await page.clock.install()
    await page.goto(`/devices/${String(added.id)}`)
    const sent = changesOf(page)
    const name = page.getByRole("textbox", { name: "Name", exact: true })
    const saved = page.locator(".device-buttons").getByText("Saved")
    await expect(page.getByRole("button", { name: /^(Edit|Save|Cancel)$/ })).toHaveCount(0)
    await expect(page.locator(".pill.unset")).toHaveText(["Device type", "Owner", "Room"])

    // The text itself opens its field, Enter saves it, and the focus stays there
    await page.locator("h1").click()
    await expect(name).toBeFocused()
    await name.fill(" Teapot ")
    await page.keyboard.press("Enter")
    await expect(page.locator("h1")).toHaveText("Teapot")
    await expect(name).toHaveCount(0)
    await expect(page.getByRole("button", { name: "Edit name" })).toBeFocused()
    await expect(saved).toBeVisible()
    await page.clock.runFor(11_000)
    await expect(saved).toHaveCount(0)

    // A click elsewhere saves it too, and still does what it does
    await page.getByRole("button", { name: "Edit vendor" }).click()
    await page.getByRole("textbox", { name: "Vendor" }).fill("Acme")
    await page.getByText("Add notes").click()
    await expect(page.locator(".facts")).toContainText(/Vendor\s*Acme/)
    await expect(page.getByRole("textbox", { name: "Notes" })).toBeFocused()
    await page.keyboard.type("In the kitchen")
    await page.keyboard.press("Enter") // another line
    await page.keyboard.type("Broken")
    await page.getByRole("heading", { name: "Uptime" }).click()
    await expect(page.getByRole("textbox", { name: "Notes" })).toHaveCount(0)
    await expect(page.locator(".notes")).toHaveText("In the kitchen\nBroken", { useInnerText: true })

    await pick(page, "Device type", "Phone")
    await expect(page.getByRole("button", { name: "Device type: Phone" })).toBeFocused()
    await page.getByRole("button", { name: "Known: mark as new again" }).click()
    await page.getByRole("button", { name: "New: mark as no longer new" }).click()
    await expect(page.getByRole("button", { name: /^Known/ })).toBeFocused()
    await pick(page, "Device type", "No device type")
    await expect(page.locator(".pill.unset")).toHaveCount(3)
    const [type] = (sent[3]?.[1] as { deviceTypeId: number }).deviceTypeId > 0 ? sent.splice(3, 1) : []
    expect(type?.[0]).toBe("PATCH")
    expect(sent.map(([, body]) => body)).toEqual([
        { name: "Teapot" }, { vendorName: "Acme" }, { notes: "In the kitchen\nBroken" }, { known: false }, { known: true }, { deviceTypeId: null },
    ])
    await expect(page.getByRole("alert")).toHaveCount(0)
    await request.delete(`/api/devices/${String(added.id)}`)
})

test("a field that isn't changed, or is left with Escape, sends nothing", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:08", name: "Kettle" } })).json() as FoundDevice
    const path = `/api/devices/${String(added.id)}`
    await page.goto(`/devices/${String(added.id)}`)
    const sent = changesOf(page)
    const name = page.getByRole("textbox", { name: "Name", exact: true })
    const pencil = page.getByRole("button", { name: "Edit name" })
    await retype(page, "name", "Kettle ")
    await expect(pencil).toBeFocused()
    await pencil.click()
    await page.getByRole("heading", { name: "Uptime" }).click()
    await expect(name).toHaveCount(0)
    await pencil.click()
    await name.fill("Teapot")
    await page.keyboard.press("Escape")
    await expect(pencil).toBeFocused()
    await expect(page.locator("h1")).toHaveText("Kettle")
    await pick(page, "Owner", "No owner")
    await expect(page.getByText("Saved")).toHaveCount(0)
    expect(sent).toEqual([])
    // Another window takes the focus, but not from the page's field
    await pencil.click()
    await name.fill("Teapot")
    await name.dispatchEvent("blur")
    await expect(name).toBeVisible()
    expect(sent).toEqual([])
    // What was changed elsewhere meanwhile stays
    await request.patch(path, { data: { notes: "From elsewhere" } })
    await page.keyboard.press("Enter")
    await expect(page.locator("h1")).toHaveText("Teapot")
    await expect(page.locator(".notes")).toHaveText("From elsewhere")
    expect(sent).toEqual([["PATCH", { name: "Teapot" }]])
    await request.delete(path)
})

test("the pencil saves while editing, and has no ring after it", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:08", name: "Kettle" } })).json() as FoundDevice
    await page.goto(`/devices/${String(added.id)}`)
    await opened(page)
    const sent = changesOf(page)
    const ring = async (label: string): Promise<string> => await page.getByRole("button", { name: label }).evaluate(button => getComputedStyle(button).outlineStyle)
    for (const [what, field, text] of [["name", "Name", "Teapot"], ["DNS name", "DNS name", "teapot.lan"], ["DNS name", "DNS name", "pot.lan"], ["vendor", "Vendor", "Acme"], ["notes", "Notes", "Broken"]] as const) {
        await page.getByRole("button", { name: `Edit ${what}` }).dblclick() // the second click doesn't close it
        const input = page.getByRole("textbox", { name: field, exact: true })
        await input.fill(text)
        await page.getByRole("button", { name: `Save ${what}` }).click()
        await expect(input).toHaveCount(0)
        await expect(page.getByRole("button", { name: `Edit ${what}` })).toBeFocused()
    }
    expect(sent.map(([, body]) => body)).toEqual([{ name: "Teapot" }, { dnsName: "teapot.lan" }, { dnsName: "pot.lan" }, { vendorName: "Acme" }, { notes: "Broken" }])
    await retype(page, "name", "Kettle")
    await expect(page.locator("h1")).toHaveText("Kettle")
    await expect(page.getByRole("button", { name: "Edit name" })).toBeFocused()
    expect(await ring("Edit name")).toBe("none")
    await expect(page.locator(".tooltip")).toBeHidden()
    await page.keyboard.press("Tab")
    await page.keyboard.press("Shift+Tab")
    await expect(page.getByRole("button", { name: "Edit name" })).toBeFocused()
    expect(await ring("Edit name")).toBe("solid") // for whoever uses the keyboard
    await page.getByRole("link", { name: "Back to the devices" }).click()
    await expect(page).toHaveURL(/\/$/)
    await request.delete(`/api/devices/${String(added.id)}`)
})

test("a field that can't be saved stays open with what was typed", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:08", name: "Kettle" } })).json() as FoundDevice
    const path = `/api/devices/${String(added.id)}`
    await page.goto(`/devices/${String(added.id)}`)
    await page.route(`**${path}`, route => route.fulfill({ status: 500, json: { error: "it broke" } }))
    await page.getByRole("button", { name: "Edit name" }).click()
    const name = page.getByRole("textbox", { name: "Name", exact: true })
    await name.fill("Teapot")
    await page.getByRole("heading", { name: "Uptime" }).click()
    await expect(page.getByRole("alert")).toHaveText(/it broke/i)
    await expect(name).toHaveValue("Teapot")
    problems.length = 0 // the browser itself reports the failure
    await page.unroute(`**${path}`)
    await name.press("Enter")
    await expect(page.locator("h1")).toHaveText("Teapot")
    await expect(name).toHaveCount(0)
    await expect(page.getByRole("alert")).toHaveCount(0)
    await request.delete(path)
})

test("editing a device moves nothing", async ({ page, request }) => {
    const find = async (): Promise<FoundDevice | undefined> => (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await expect.poll(find).toBeDefined() // the first scan
    const id = (await find())?.id
    const path = `/api/devices/${String(id)}`
    await request.patch(path, { data: { known: true } })
    await page.route("**/api/devices", async route => {
        const found = await (await route.fetch()).json() as Array<{ macs: object[] }>
        await route.fulfill({ json: found.map(device => ({ ...device, macs: device.macs.map(mac => ({ ...mac, vendor: "Scanned vendor" })) })) })
    })
    const places = async (): Promise<unknown[]> => await Promise.all([
        page.locator(".device-icon"), page.locator(".pill.online").first(), page.locator(".pill.known"), page.locator(".device-header .pill.label").first(), page.locator(".facts"),
        page.locator(".facts > div").nth(2), page.locator(".device-buttons button"), page.getByRole("heading", { name: "Uptime" }), page.locator(".notes"),
        page.getByRole("heading", { name: "Notes" }),
    ].map(one => one.boundingBox()))
    const pencils = page.locator(".pencil:visible")
    const long = "A line that is too long for a phone, and so goes on below. ".repeat(4)
    for (const [width, details] of [
        [1280, { name: "Laptop", vendorName: "Acme", dnsName: "laptop.lan", notes: `${long}\n\nBroken` }], [1280, { name: "", vendorName: "", dnsName: "", notes: "" }],
        [360, { name: "Laptop", vendorName: "Acme", dnsName: "laptop.lan", notes: long }],
    ] as const) {
        await page.setViewportSize({ width, height: 800 })
        await request.patch(path, { data: details })
        await page.goto(`/devices/${String(id)}`)
        await expect(page.locator(".facts")).toContainText("%")
        await opened(page)
        const before = await places()
        for (const [pencil, field, value] of [
            ["name", "Name", details.name], ["DNS name", "DNS name", details.dnsName], ["vendor", "Vendor", details.vendorName], ["notes", "Notes", details.notes],
        ] as const) {
            await page.getByRole("button", { name: `Edit ${pencil}`, exact: true }).click()
            const input = page.getByRole("textbox", { name: field, exact: true })
            await expect(input).toBeFocused()
            await expect(pencils).toHaveCount(4)
            await expect(page.getByRole("button", { name: `Save ${pencil}`, exact: true })).toBeVisible()
            await page.evaluate(() => { scrollTo({ top: 0, behavior: "instant" }) })
            expect(await places(), `${pencil} at ${String(width)}`).toEqual(before)
            await page.keyboard.type("!")
            await expect(input).toHaveValue(`${value}!`) // after the text that is there
            await page.keyboard.press("Escape")
            await expect(pencils).toHaveCount(4)
            await page.evaluate(() => { scrollTo({ top: 0, behavior: "instant" }) })
            expect(await places(), `after ${pencil}`).toEqual(before)
        }
        // Nor does "Saved"
        await page.getByRole("button", { name: /^Known/ }).click()
        await expect(page.getByText("Saved")).toBeVisible()
        await page.getByRole("button", { name: /^New/ }).click()
        await expect(page.locator(".pill.known")).toBeVisible()
        expect(await places()).toEqual(before)
    }
    await request.patch(path, { data: { name: "", vendorName: "", dnsName: "", notes: "" } })
})

test("a field covers nothing beside it", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    const path = `/api/devices/${String(wifi?.id)}`
    await request.patch(path, { data: { name: "Laptop", vendorName: "Acme" } })
    await page.route("**/api/devices", async route => {
        const found = await (await route.fetch()).json() as Array<{ macs: object[] }>
        await route.fulfill({ json: found.map(device => ({ ...device, macs: device.macs.map(mac => ({ ...mac, vendor: "Scanned vendor" })) })) })
    })
    await page.goto(`/devices/${String(wifi?.id)}`)
    await opened(page)
    // As far as its outline goes
    const edges = async (pencil: string): Promise<{ right: number, bottom: number }> => {
        await page.getByRole("button", { name: `Edit ${pencil}` }).click()
        return await page.locator(".in-place input").evaluate(input => {
            const { right, bottom } = input.getBoundingClientRect()
            const { outlineWidth, outlineOffset } = getComputedStyle(input)
            const outline = parseFloat(outlineWidth) + parseFloat(outlineOffset)
            return { right: right + outline, bottom: bottom + outline }
        })
    }
    expect((await edges("vendor")).bottom).toBeLessThan((await page.locator(".scanned").boundingBox())?.y ?? 0)
    await page.keyboard.press("Escape")
    expect((await edges("name")).right).toBeLessThan(((await page.locator(".device-header .pill.online").boundingBox())?.x ?? 0) - 2)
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
