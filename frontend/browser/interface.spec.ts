// The whole app in a real browser. It scans a network with two other containers, "laptop-wifi" and "laptop-cable".
import { expect, test, type APIRequestContext, type Locator } from "@playwright/test"
import { devices, fillLabels, pick, pretendToBe, problems, sidewaysScroll, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

// The two containers that are one laptop
async function laptop(request: APIRequestContext): Promise<FoundDevice[]> {
    const ips = [process.env["WIFI_IP"], process.env["CABLE_IP"]]
    return (await devices(request)).filter(device => ips.includes(device.ip))
}

test("a laptop's Wi-Fi and Ethernet become one device, and can be split again", async ({ page, request }) => {
    await expect.poll(async () => (await laptop(request)).length).toBe(2)
    const [wifi, cable] = await laptop(request)
    await page.goto("/")
    for (const device of [wifi, cable]) {
        await page.getByRole("row").filter({ hasText: device?.macs[0]?.mac }).getByRole("checkbox").check()
    }
    await page.getByRole("button", { name: "Merge" }).click()
    await page.getByRole("dialog").getByRole("radio").first().check()
    await page.getByRole("dialog").getByRole("button", { name: "Merge" }).click()
    await expect(page.getByRole("dialog")).toBeHidden()
    const row = page.getByRole("row").filter({ hasText: "+1" })
    await expect(row).toHaveCount(1)
    await expect(row).toContainText("Online")
    expect(await laptop(request)).toHaveLength(1)

    await row.getByRole("link").first().click()
    for (const device of [wifi, cable]) {
        await expect(page.getByRole("button", { name: `Split off ${device?.macs[0]?.mac ?? "?"}` })).toBeVisible()
    }
    await page.getByRole("button", { name: /^Split off/ }).first().click()
    await page.getByRole("dialog").getByRole("button", { name: "Split" }).click()
    await expect(page.getByRole("button", { name: /^Split off/ })).toHaveCount(0)
    expect(await laptop(request)).toHaveLength(2)
})

test("a refresh loses neither an edit in progress nor the filters", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:01", name: "Before" } })).json() as FoundDevice
    await page.clock.install()
    await page.goto(`/devices/${String(added.id)}`)
    await pick(page, "Device type", "Phone")
    await page.getByRole("button", { name: "Edit name" }).click()
    await page.getByLabel("Name", { exact: true }).fill("AC/DC <b>speaker</b>")
    await request.patch(`/api/devices/${String(added.id)}`, { data: { name: "Changed elsewhere" } })
    const refreshed = page.waitForResponse("**/api/status")
    await page.clock.fastForward(16 * 60_000)
    await refreshed
    await expect(page.locator("h1")).toHaveText("Changed elsewhere")
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("AC/DC <b>speaker</b>")
    await page.keyboard.press("Enter")
    await expect(page.locator("h1")).toHaveText("AC/DC <b>speaker</b>")

    await page.getByRole("link", { name: "Devices", exact: true }).click()
    await pick(page, "Device type", "Phone")
    await expect(page.getByRole("button", { name: /^Scan target/ })).toHaveCount(0) // there is only one
    await page.getByLabel("Search devices").fill("ac/dc")
    await page.getByRole("button", { name: "Offline", exact: true }).click()
    await expect(page.locator("tbody tr:visible")).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole("button", { name: "Device type: Phone" })).toBeVisible()
    await expect(page.getByRole("button", { name: "Offline", exact: true })).toHaveAttribute("aria-pressed", "true")
    await expect(page.locator("tbody tr:visible")).toHaveCount(1)
})

test("new devices are marked as no longer new, and ticked ones deleted", async ({ page, request }) => {
    await page.goto("/")
    const row = page.getByRole("row").filter({ has: page.getByRole("button", { name: /^New/ }) }).first()
    const mac = /([0-9A-F]{2}:){5}[0-9A-F]{2}/.exec(await row.innerText())?.[0] ?? "?"
    const sameRow = page.getByRole("row").filter({ hasText: mac })
    await row.getByRole("button", { name: /^New/ }).click()
    await expect(sameRow.getByRole("button", { name: /^New/ })).toHaveCount(0)
    await expect(page).toHaveURL("/")

    await request.post("/api/devices", { data: { mac: "00:11:22:00:00:02", name: "Old thing" } })
    await page.reload()
    await page.getByLabel("Select Old thing").check()
    await page.getByRole("button", { name: "Delete" }).click()
    await expect(page.getByRole("dialog")).toContainText("Old thing")
    await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click()
    await expect(page.getByRole("dialog")).toBeHidden()
    await expect(page.getByLabel("Select Old thing")).toHaveCount(0)
})

test("a device is deleted from its page, after a confirmation", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:05", name: "Broken lamp" } })).json() as FoundDevice
    await page.goto(`/devices/${String(added.id)}`)
    await page.locator(".device-page").evaluate(async opened => { await Promise.all(opened.getAnimations().map(one => one.finished)) })
    const remove = page.getByRole("button", { name: "Delete" })
    const cancel = page.getByRole("button", { name: "Cancel" })
    const header = page.locator(".device-header .grow")
    const edges = async (button: Locator): Promise<DOMRect> => await button.evaluate(one => one.getBoundingClientRect().toJSON() as DOMRect)
    for (const width of [1280, 390, 320]) {
        await page.setViewportSize({ width, height: 800 })
        const [place, before] = [await edges(remove), await header.boundingBox()]
        await remove.click()
        await expect(cancel).toBeFocused()
        // It covers all of Delete
        const over = await edges(cancel)
        expect(over, String(width)).toMatchObject({ top: place.top, right: place.right, bottom: place.bottom })
        expect(over.left).toBeLessThanOrEqual(place.left)
        expect(await header.boundingBox(), String(width)).toEqual(before)
        await cancel.click()
        await expect(remove).toBeFocused()
        await remove.dblclick()
        await expect(remove).toBeVisible()
    }
    await expect(page.locator("h1")).toHaveText("Broken lamp")
    await expect(page.getByRole("dialog")).toHaveCount(0)
    expect((await devices(request)).some(device => device.id === added.id)).toBe(true)
    await remove.click()
    await page.getByRole("button", { name: "Confirm" }).click()
    await expect(page).toHaveURL("/")
    await expect(page.getByLabel("Select Broken lamp")).toHaveCount(0)
    expect((await devices(request)).some(device => device.id === added.id)).toBe(false)
})

test("a backup brings a deleted device back", async ({ page, request }) => {
    const details = { name: "Kept / <i>safe</i>", notes: "In the attic" }
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:04" } })).json() as FoundDevice
    await request.patch(`/api/devices/${String(added.id)}`, { data: details })
    await page.goto("/settings")
    const downloading = page.waitForEvent("download")
    await page.getByRole("link", { name: "Export" }).click()
    const download = await downloading
    expect(download.suggestedFilename()).toMatch(/^lancensus-\d{4}-\d\d-\d\d\.json$/)
    await request.delete(`/api/devices/${String(added.id)}`)

    const picker = page.getByLabel("Backup file")
    await picker.setInputFiles({ name: "photo.json", mimeType: "application/json", buffer: Buffer.from("null") })
    await expect(page.getByRole("alert")).toHaveText("photo.json isn't a LANCensus backup that this version can import")
    await picker.setInputFiles(await download.path())
    await page.getByRole("dialog").getByRole("button", { name: "Import" }).click()
    await expect(page.getByText(/^Imported: 1 device added/)).toBeVisible()
    const back = (await devices(request)).find(device => device.macs[0]?.mac === "00:11:22:00:00:04")
    expect(back).toMatchObject({ ...details, known: true })
    const file = await (await request.get("/api/backup")).text()
    expect(file).toContain(`"ip": "${process.env["WIFI_IP"] ?? "?"}"`)
})

test("a device's page shows its uptime, and it can be muted", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await page.goto(`/devices/${String(wifi?.id)}`)
    await expect(page.locator(".facts")).toContainText(/Uptime, 30 days\s*100%/)
    await expect(page.getByRole("img", { name: "Online in the last 30 days: 100%" })).toBeVisible()
    await expect(page.getByRole("heading", { name: "Addresses" })).toHaveCount(0) // it has only one
    await expect(page.locator(".device-header .title + .pill")).toHaveText("Online")
    await expect(page.locator(".facts")).toContainText(/Online for\s*(Less than a minute|\d+ minutes?)(?! ago)/)
    await page.getByRole("button", { name: "24 hours" }).click()
    await expect(page.getByText("Each bar is an hour")).toBeVisible()
    await expect(page.locator(".legend li")).toHaveText(["Online"]) // the only one in the bars
    await page.locator("svg.timeline").hover({ position: { x: 2, y: 5 } })
    await expect(page.getByRole("tooltip")).toHaveText(/^Unknown: .* \d\d:00:00 to /) // before it was first seen
    await expect(page.getByRole("img", { name: "Online in the last 24 hours: 100%" })).toBeVisible()

    // Only if there is somewhere to send notifications to
    const notifications = page.getByRole("button", { name: "Notifications" })
    await expect(page.getByRole("button", { name: /^(Known|New): / })).toBeVisible()
    await expect(notifications).toHaveCount(0)
    await request.patch("/api/notifications", { data: { url: "http://127.0.0.1:1/notify/secret" } })
    await page.reload()
    await expect(notifications).toHaveAttribute("aria-pressed", "true")
    await notifications.click()
    await expect(notifications).toHaveAttribute("aria-pressed", "false")
    await request.patch("/api/notifications", { data: { url: "" } })

    const never = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:06" } })).json() as FoundDevice
    await page.goto(`/devices/${String(never.id)}`)
    await expect(page.locator(".facts")).toContainText(/Uptime, 30 days\s*No data/)
})

test("it scans on request, and shows on every page when a scan fails", async ({ page }) => {
    await page.goto("/settings")
    await expect(page.getByText("Working")).toBeVisible()
    const target = await page.locator(".targets b").first().boundingBox()
    const working = await page.getByText("Working").first().boundingBox()
    expect((working?.x ?? 0) - (target?.x ?? 0) - (target?.width ?? 0)).toBeCloseTo(24, 0)
    await page.getByRole("button", { name: "Scan now" }).click()
    await expect(page.getByRole("button", { name: "Scanning…" })).toBeDisabled()
    await expect(page.getByRole("button", { name: "Scan now" })).toBeEnabled({ timeout: 20_000 })

    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        const status = await response.json() as { targets: object[] }
        const [target] = status.targets
        await route.fulfill({ json: { ...status, targets: [{ ...target, error: "the interface is down", failingSince: new Date().toISOString() }] } })
    })
    for (const path of ["/", "/labels", "/settings", "/api-docs"]) {
        await page.goto(path)
        await expect(page.locator(".warnings")).toContainText("the interface is down")
    }
})

test("it works from the keyboard", async ({ page }) => {
    await page.goto("/")
    const add = page.getByRole("button", { name: "Add device" })
    await add.focus()
    await page.keyboard.press("Enter")
    await expect(page.getByLabel("MAC address", { exact: true })).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(add).toBeFocused()
    await page.locator("tbody a.name").first().focus()
    await page.keyboard.press("Enter")
    await expect(page).toHaveURL(/\/devices\/\d+/)
    await expect(page.locator("main")).toBeFocused()
})

test("one tab is chosen at a time, and New is one of them", async ({ page, request }) => {
    await request.post("/api/devices", { data: { mac: "00:11:22:00:00:A7", name: "Known and offline" } })
    await page.goto("/")
    const tabs = page.getByRole("group", { name: "Show" })
    const known = page.getByLabel("Select Known and offline")
    await expect(tabs.getByRole("button")).toHaveText(["All", "Online", "Offline", "New"])
    for (const [tab, shown] of [["Offline", true], ["New", false], ["All", true]] as const) {
        await tabs.getByRole("button", { name: tab }).click()
        await expect(tabs.locator("[aria-pressed=true]")).toHaveText([tab])
        await expect(known).toBeVisible({ visible: shown })
    }
    await page.getByRole("button", { name: /^\d+ new$/ }).click()
    await expect(tabs.locator("[aria-pressed=true]")).toHaveText(["New"])
    await expect(known).toBeHidden()
})

test("the columns keep their widths, whatever the filters hide", async ({ page, request }) => {
    const long = { mac: "00:11:22:00:00:A8", name: "The only device with such a very long name, by far" }
    const added = await (await request.post("/api/devices", { data: long })).json() as FoundDevice
    const owner = await (await request.post("/api/owners", { data: { name: "Somebody with a long name" } })).json() as { id: number }
    await request.patch(`/api/devices/${String(added.id)}`, { data: { ownerId: owner.id } })
    await page.goto("/")
    const device = page.getByLabel(`Select ${long.name}`)
    const widths = async (): Promise<number[]> => await page.locator("thead th").evaluateAll(cells => cells.map(cell => cell.getBoundingClientRect().width))
    for (const width of [1280, 1920, 390]) {
        await page.setViewportSize({ width, height: 800 })
        await page.getByRole("button", { name: "All", exact: true }).click()
        await expect(device).toBeVisible()
        const all = await widths()
        for (const tab of ["Online", "New", "Offline"]) {
            await page.getByRole("group", { name: "Show" }).getByRole("button", { name: tab }).click()
            await expect(device).toBeVisible({ visible: tab === "Offline" })
            expect(await widths(), `${tab} at ${String(width)}`).toEqual(all)
        }
    }
    // Also with nothing left, and what is hidden takes no room
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.getByRole("button", { name: "All", exact: true }).click()
    const all = await widths()
    await page.getByLabel("Search devices").fill("no such device")
    await expect(page.getByText("No matches")).toBeVisible()
    expect(await widths()).toEqual(all)
    expect((await page.locator(".hidden-row").boundingBox())?.height).toBe(0)
    // Only the header's own line is above the message
    const header = await page.locator("thead").boundingBox()
    expect((await page.locator(".empty").boundingBox())?.y).toBeCloseTo((header?.y ?? 0) + (header?.height ?? 0), 1)
    await expect(page.locator(".empty")).toHaveCSS("border-top-width", "0px")
    await request.delete(`/api/devices/${String(added.id)}`)
    await request.delete(`/api/owners/${String(owner.id)}`)
})

test("every column fits in a window of 1280 pixels, and the vendor is cut short for that", async ({ page, request }) => {
    const long = "A name that is much too long"
    const created = async (path: string, data: object): Promise<number> => (await (await request.post(path, { data })).json() as { id: number }).id
    const device = await created("/api/devices", { mac: "00:11:22:00:00:A9", name: long })
    const owner = await created("/api/owners", { name: long })
    const room = await created("/api/rooms", { name: long })
    await request.patch(`/api/devices/${String(device)}`, { data: { ownerId: owner, roomId: room, vendorName: `${long}, and then some more` } })
    const portScan = { at: "2026-01-01T00:00:00Z", from: 1, to: 65535, open: Array.from({ length: 60 }, (_, index) => 8000 + index) }
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: (await response.json() as object[]).map(one => ({ ...one, portScan, inventory: "homebox", inventoryItem: { name: long, link: "http://homebox.example/item/1" } })) })
    })
    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...await response.json() as object, inventory: { id: "homebox", name: "Homebox" } } })
    })
    await page.goto("/")
    await expect(page.locator("th.column")).toHaveCount(11)
    const vendor = page.locator("tbody tr:visible").filter({ hasText: "and then some more" }).locator("td.vendor")
    await expect(vendor).toBeVisible()
    for (const width of [1280, 1366, 1440, 1600, 1920]) {
        await page.setViewportSize({ width, height: 800 })
        expect(await page.locator(".table").evaluate(table => table.scrollWidth - table.clientWidth), String(width)).toBe(0)
    }
    await page.setViewportSize({ width: 1280, height: 800 })
    for (const header of await page.locator("th.column button").all()) {
        expect(await header.evaluate(button => button.scrollWidth - (button.closest("th")?.clientWidth ?? 0)), await header.innerText()).toBeLessThanOrEqual(0)
    }
    expect(await vendor.locator("span").evaluate(cell => cell.scrollWidth > cell.clientWidth)).toBe(true)
    await request.delete(`/api/devices/${String(device)}`)
    await request.delete(`/api/owners/${String(owner)}`)
    await request.delete(`/api/rooms/${String(room)}`)
})

test("a stranger sees only the sign-in page", async ({ page }) => {
    const asked: string[] = []
    page.on("request", request => asked.push(new URL(request.url()).pathname))
    await pretendToBe(page, null)
    await page.goto("/devices/1?sign-in=denied")
    await expect(page.getByRole("alert")).toHaveText("You are not authorised to view this application.")
    await expect(page.getByRole("link", { name: "Log in with Authelia" })).toHaveAttribute("href", "/auth/login?to=%2Fdevices%2F1")
    await expect(page.getByRole("navigation")).toHaveCount(0)
    expect(asked.filter(path => path.startsWith("/api/"))).toEqual(["/api/me"])
})

test("a password logs in without the provider", async ({ page }) => {
    await pretendToBe(page, null, { oidc: false, provider: "" })
    await page.route("**/auth/password", async route => {
        const right = (route.request().postDataJSON() as { password: string }).password === "twelve chars"
        if (right) {
            await pretendToBe(page, { name: "boss", role: "admin" })
        }
        await route.fulfill(right ? { status: 204 } : { status: 403, json: { error: "that username or password is wrong" } })
    })
    await page.goto("/labels?sign-in=out")
    await expect(page.getByText("You are logged out.")).toBeVisible()
    await expect(page.getByRole("link")).toHaveCount(0)
    await page.getByLabel("Username").fill("boss")
    await page.getByLabel("Password").fill("wrong")
    await page.keyboard.press("Enter")
    await expect(page.getByRole("alert")).toHaveText("That username or password is wrong")
    problems.length = 0 // the browser itself reports the refusal
    await page.getByLabel("Password").fill("twelve chars")
    await page.keyboard.press("Enter")
    await expect(page.locator("h1")).toHaveText("Labels")
    await expect(page.getByLabel("Logged in as boss")).toBeVisible()
    await expect(page).toHaveURL("/labels")
})

test("both ways in are offered, and a provider alone is gone to directly", async ({ page }) => {
    await page.route("**/auth/login?*", route => route.fulfill({ contentType: "text/html", body: "<title>The provider</title>" }))
    await pretendToBe(page, null)
    await page.goto("/labels")
    await expect(page.getByRole("button", { name: "Log in" })).toBeVisible()
    await expect(page.getByRole("link", { name: "Log in with Authelia" })).toBeVisible()
    await pretendToBe(page, null, { password: false })
    await page.goto("/labels")
    await expect(page).toHaveURL("/auth/login?to=%2Flabels")
    // Otherwise logging out, or a failure, would lead straight back in
    for (const result of ["out", "denied"]) {
        await page.goto(`/?sign-in=${result}`)
        await expect(page.getByRole("link", { name: "Log in with Authelia" })).toBeVisible()
        await expect(page.getByLabel("Password")).toHaveCount(0)
    }
})

test("a viewer finds nothing that changes anything", async ({ page, request }) => {
    await pretendToBe(page, { name: "Zoë", role: "viewer" })
    const [first] = await devices(request)
    // Every button that is left. The user menu is a <summary>
    const allowed = /^(All.*|(Total|Online|Offline|New)\s+\d+(\s+\d+ unknown)?|Online|Offline|New|Copy .+|Device.*|Owner|Room|IP address.*|Vendor|Status|Uptime.*|Last seen|Columns|\d+ new|Menu|Collapse the sidebar|Dark mode|Show only .+|(24 hours|\d+ days)\s+.+)$/
    for (const path of ["/", `/devices/${String(first?.id)}`]) {
        await page.goto(path)
        await expect(page.locator("main .panel").first()).toBeVisible()
        await expect(page.getByRole("navigation").locator(".links a")).toHaveText(["Devices"])
        for (const button of await page.getByRole("button").all()) {
            const label = await button.getAttribute("aria-label") ?? ""
            // A label in the list only filters it
            expect(label === "Dark mode" || /^(Show only|Copy) /.test(label) ? label : await button.innerText(), path).toMatch(allowed)
        }
        await expect(page.getByRole("checkbox")).toHaveCount(0)
    }
    for (const path of ["/labels", "/settings", "/api-docs"]) {
        await page.goto(path)
        await expect(page.getByText("There is no such page.")).toBeVisible()
    }
    await page.getByLabel("Logged in as Zoë").click()
    await expect(page.getByText("Viewer", { exact: true })).toBeVisible()
    await expect(page.getByRole("button", { name: "Log out" })).toBeVisible()
})

test("an expired session blocks everything until the next login", async ({ page, request }) => {
    const [first] = await devices(request)
    await pretendToBe(page, { name: "Zoë", role: "admin" })
    await page.goto(`/devices/${String(first?.id)}`)
    await page.getByRole("button", { name: "Edit notes" }).click()
    await page.getByLabel("Notes", { exact: true }).fill("Typed for a long time")
    const everything = /\/api\/(devices|status|device-types|owners|rooms)/
    await page.route(everything, route => route.fulfill({ status: 401, json: { error: "no" } }))
    await page.keyboard.press("Tab")
    const expired = page.getByRole("alertdialog", { name: "Your session has expired" })
    await expect(expired).toBeVisible()
    await expect(expired.getByRole("link", { name: "Log in" })).toHaveAttribute("href", `/devices/${String(first?.id)}`)
    await page.keyboard.press("Escape")
    await page.keyboard.press("Escape")
    await expect(expired).toBeVisible()
    await expect(page.getByRole("button", { name: "Delete" }).click({ timeout: 500 })).rejects.toThrow()
    problems.length = 0 // the browser itself reports the refusals

    // Logged in again in another tab: the edit is still there
    await page.unroute(everything)
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")))
    await expect(expired).toHaveCount(0)
    await expect(page.getByLabel("Notes", { exact: true })).toHaveValue("Typed for a long time")
})

test("the app has the title from its settings, and a logo", async ({ page }) => {
    await page.goto("/")
    await expect(page.locator(".brand")).toHaveText("Tom & Jerry")
    await expect(page).toHaveTitle(/^Tom & Jerry/)
    const version = page.locator(".version").getByRole("link")
    await expect(version).toHaveText(/^LANCensus v\d+\.\d+\.\d+$/) // and no other link, as the update check is off
    await expect(version).toHaveAttribute("href", "https://github.com/zodac/LANCensus")
    await expect.poll(() => page.locator(".brand img").evaluate((logo: HTMLImageElement) => logo.naturalWidth)).toBeGreaterThan(0)
})

test("a newer version is offered beside the version", async ({ page }) => {
    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        await route.fulfill({ json: { ...await response.json() as object, newerVersion: "99.1.0" } })
    })
    await page.goto("/")
    const update = page.locator(".version").getByRole("link", { name: "Update available: v99.1.0" })
    await expect(update).toHaveAttribute("href", "https://github.com/zodac/LANCensus/releases/tag/99.1.0")
})

test("the list shows each device's last day, and fills the window", async ({ page }) => {
    // The app has only just started, and the current hour isn't shown
    const labels = { deviceTypeId: 1, ownerId: 1, roomId: 1 } // or their columns would be hidden
    const hours = [...Array<string>(22).fill("unknown", 1).fill("failed", 0, 1), "partial", "online"]
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const devices = await response.json() as object[]
        await route.fulfill({ response, json: devices.map(device => ({ ...device, ...labels, hours, hoursUntil: new Date(2026, 0, 2, 5).toISOString() })) })
    })
    await page.goto("/")
    const row = page.getByRole("row").filter({ hasText: process.env["WIFI_IP"] })
    const day = row.getByRole("img", { name: /^Online in 2 of the last 24 hours, 1 of them only partly$/ })
    // Unknown hours are gaps, unlike the first, whose scans failed
    await expect(day.locator("path.failed")).toHaveAttribute("d", "M0 10h5v10h-5z")
    await expect(day.locator("path.unknown")).toHaveCount(0)
    // The last bar, which says its hour under the mouse
    await expect(day.locator("path.online")).toHaveAttribute("d", "M138 0h5v20h-5z")
    await day.hover({ position: { x: ((await day.boundingBox())?.width ?? 0) - 3, y: 5 } })
    await expect(page.getByRole("tooltip")).toHaveText("Online: 04:00 to 05:00")
    for (const width of [820, 1024, 1280, 1920, 2560]) {
        await page.setViewportSize({ width, height: 800 })
        const panel = await page.locator(".table").boundingBox()
        expect((panel?.x ?? 0) + (panel?.width ?? 0), String(width)).toBeCloseTo(width - 24, 0)
        expect(await sidewaysScroll(page), String(width)).toBe(0)
        const hidden = await page.locator(".table").evaluate(table => table.scrollWidth - table.clientWidth)
        expect(hidden > 0, `${String(width)}: a narrow window scrolls the table`).toBe(width < 1100)
    }
    // A phone keeps a MAC address on one line
    await page.setViewportSize({ width: 390, height: 800 })
    expect((await page.locator("td .mono.small").first().boundingBox())?.height).toBeLessThan(20)
    // To its last column
    await page.setViewportSize({ width: 820, height: 800 })
    await page.getByRole("button", { name: "Last seen" }).click()
    await expect(page.locator("th[aria-sort]")).toContainText("Last seen")
})

test("columns are moved on the table's header, and hidden, and stay so", async ({ page }) => {
    const headers = async (): Promise<string[]> => (await page.locator("th.column").allInnerTexts()).map(text => text.replace(/[▲▼]/, "").trim())
    const usual = ["Device Name", "Device type", "Owner", "Room", "IP address", "Vendor", "Status", "Last seen", "Uptime (24h)"]
    const middle = async (name: string): Promise<{ x: number, y: number, width: number }> => {
        const box = await page.locator("th.column").filter({ hasText: name }).boundingBox()
        return box ? { x: box.x + box.width / 2, y: box.y + box.height / 2, width: box.width } : { x: 0, y: 0, width: 0 }
    }
    await fillLabels(page)
    await page.goto("/")
    await expect.poll(headers).toEqual(usual)
    const sorted = page.locator("th[aria-sort]")
    await expect(sorted).toContainText("IP address")

    // Dragged by its button, and that doesn't sort
    const from = await page.getByRole("button", { name: "Status" }).boundingBox()
    const to = await middle("Owner")
    await page.mouse.move((from?.x ?? 0) + 10, to.y)
    await page.mouse.down()
    await page.mouse.move(to.x - to.width / 4, to.y, { steps: 5 })
    await expect(page.locator(".drop-before")).toContainText("Owner")
    await page.mouse.up()
    const moved = ["Device Name", "Device type", "Status", "Owner", "Room", "IP address", "Vendor", "Last seen", "Uptime (24h)"]
    await expect.poll(headers).toEqual(moved)
    await expect(sorted).toContainText("IP address")
    await expect(page.locator("tbody tr").first().locator("td").nth(3)).toHaveText(/Online|Offline|Unknown/)
    await page.getByRole("button", { name: "Vendor" }).click()
    await expect(sorted).toContainText("Vendor")

    // The menu, from the keyboard
    await page.getByRole("button", { name: "Columns" }).focus()
    await page.keyboard.press("Enter")
    const menu = page.getByRole("group", { name: "Columns" })
    await expect(menu.getByLabel("Device Name", { exact: true })).toBeDisabled()
    await menu.getByLabel("Room", { exact: true }).uncheck()
    const left = menu.getByRole("button", { name: "Move Uptime (24h) left" })
    await left.focus()
    await page.keyboard.press("Enter")
    await expect(left).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(menu).toBeHidden()
    const chosen = ["Device Name", "Device type", "Status", "Owner", "IP address", "Vendor", "Uptime (24h)", "Last seen"]
    await expect.poll(headers).toEqual(chosen)
    await page.reload()
    await expect.poll(headers).toEqual(chosen)

    await page.getByRole("button", { name: "Columns" }).click()
    await menu.getByRole("button", { name: "Reset" }).click()
    await expect.poll(headers).toEqual(usual)
})

test("the logo leads to the devices", async ({ page }) => {
    await page.goto("/labels")
    await page.getByRole("link", { name: "Tom & Jerry" }).click()
    await expect(page).toHaveURL("/")
    await expect(page.locator("tbody tr").first()).toBeVisible()
})

test("a click on a row opens the device with a short animation, unless the browser asks for none", async ({ page }) => {
    const animation = async (): Promise<string> => await page.locator(".device-page").evaluate(opened => getComputedStyle(opened).animationName)
    for (const [reducedMotion, name] of [["no-preference", "open"], ["reduce", "none"]] as const) {
        await page.emulateMedia({ reducedMotion })
        await page.goto("/")
        await page.locator("tbody tr").first().locator("td").last().click()
        await expect(page).toHaveURL(/\/devices\/\d+/)
        expect(await animation()).toBe(name)
    }
})

test("its own fonts are used, with a slash through every zero", async ({ page }) => {
    await page.goto("/")
    const address = page.locator(".mono").first()
    await address.waitFor()
    const loaded = await page.evaluate(async () => {
        await document.fonts.ready
        return [...document.fonts].filter(font => font.status === "loaded").map(font => font.family.replaceAll('"', "")).sort()
    })
    expect(loaded).toEqual(["Chivo", "Chivo Mono"])
    for (const text of [address, page.getByRole("button", { name: "Scan now" })]) {
        await expect(text).toHaveCSS("font-variant-numeric", "slashed-zero")
    }
})
